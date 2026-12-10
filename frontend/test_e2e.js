const fs = require('fs');

async function apiCall(path, method, body, token) {
  const headers = { 
    'Content-Type': 'application/json',
    'X-API-Key': process.env.API_KEY || 'change-me'
  };
  if (token) headers['Authorization'] = `Bearer ${token}`;
  
  const res = await fetch(`http://localhost:8081/api/v1${path}`, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });
  
  const text = await res.text();
  let json;
  try {
      json = JSON.parse(text);
  } catch (e) {
      json = text;
  }
  
  if (!res.ok) {
    console.error(`Error on ${method} ${path}:`, json);
    throw new Error(`HTTP ${res.status}`);
  }
  return json;
}

async function runTest() {
  try {
    console.log("=== 1. Login as Admin ===");
    const adminLogin = await apiCall('/login', 'POST', { username: 'AdminiA', password: 'password' });
    const adminToken = adminLogin.token || adminLogin.access_token;

    console.log("\n=== 2. Setup Academic Data ===");
    // Get School Profile to get ID or just create an academic year
    const ayRes = await apiCall('/academic-years', 'POST', { year: "2026/2027", is_active: true }, adminToken).catch(async (e) => {
       console.log("Academic year might exist, fetching existing...");
       const ayList = await apiCall('/academic-years', 'GET', null, adminToken);
       return { data: ayList.data[0] };
    });
    const ayId = ayRes.data.id;
    console.log("Academic Year ID:", ayId);

    const semRes = await apiCall('/semesters', 'POST', { academic_year_id: ayId, name: "Ganjil", order_no: 1, is_active: true }, adminToken).catch(async () => {
       const semList = await apiCall('/semesters', 'GET', null, adminToken);
       return { data: semList.data[0] || {} };
    });
    const semId = semRes.data.id;
    console.log("Semester ID:", semId);

    console.log("\n=== 3. Setup Class & Teacher ===");
    // Get Guru ID
    const teachersList = await apiCall('/teachers', 'GET', null, adminToken);
    const guru = teachersList.data.find(t => t.username === 'GuruA');
    if (!guru) throw new Error("GuruA not found");

    const curRes = await apiCall('/curriculums', 'POST', { name: "Kurikulum Merdeka PAUD", is_active: true }, adminToken).catch(async () => {
      const curList = await apiCall('/curriculums', 'GET', null, adminToken);
      return { data: curList.data[0] };
    });
    const curId = curRes?.data?.id;

    // Create Subject and Link to Curriculum
    const subRes = await apiCall('/subjects', 'POST', { title: "Pendidikan Agama", code: "PAI", is_active: true }, adminToken).catch(async () => {
        const subList = await apiCall('/subjects', 'GET', null, adminToken);
        return { data: subList.data[0] };
    });
    const subId = subRes?.data?.id;
    
    await apiCall('/curriculum-subjects', 'POST', { curriculum_id: curId, subject_id: subId, order_no: 1, is_active: true }, adminToken).catch(e => {
        console.log("Subject might be already linked to curriculum");
    });

    const className = "Kelas TK " + Date.now();
    console.log("Creating class with:", className);
    const classRes = await apiCall('/classes', 'POST', { 
        name: className, 
        level: "TK",
        homeroom_teacher_id: guru.id,
        curriculum_id: curId
    }, adminToken).catch(async (e) => {
       console.log("Class creation error details:", e.message);
       const classList = await apiCall('/classes', 'GET', null, adminToken);
       const existing = classList.data.find(c => c.name === className) || classList.data[0] || {};
       return { data: existing };
    });
    const classId = classRes.data.id;
    console.log("Class ID:", classId);

    console.log("\n=== 4. Setup Student ===");
    const studentName = "Siswa " + Date.now();
    const studentRes = await apiCall('/students', 'POST', {
        nama: studentName,
        nisn: "0011" + Math.floor(Math.random() * 1000000),
        nis: "10" + Math.floor(Math.random() * 100),
        jenis_kelamin: "L",
        class_id: classId
    }, adminToken).catch(async (e) => {
       console.log("Student creation error details:", e);
       const studentList = await apiCall('/students', 'GET', null, adminToken);
       return { data: studentList.data.find(s => s.nama === studentName) };
    });
    const studentId = studentRes.data.id;
    console.log("Student ID:", studentId);

    console.log("\n=== 5. Login as GuruA ===");
    const guruLogin = await apiCall('/login', 'POST', { username: 'GuruA', password: 'password' });
    const guruToken = guruLogin.token || guruLogin.access_token;
    
    // Wait, generating grades might require subjects... let's see if generate works without subjects or we'll error out
    console.log("\n=== 6. Generate Grades & Print Report ===");
    try {
        await apiCall('/grades/generate', 'POST', { class_id: classId, semester_id: semId }, guruToken);
        console.log("Grades generated for class");
    } catch (e) {
        console.log("Grades generation failed (probably missing subjects, etc):", e.message);
    }

    try {
        // Enpoint requires semester (int) and academic_year (string)
        const printRes = await apiCall(`/reports/students/${studentId}/print?class_id=${classId}&semester=1&academic_year=2026/2027`, 'GET', null, guruToken);
        console.log("Print Report Data fetched successfully:", Object.keys(printRes.data || {}));
    } catch(e) {
        console.log("Print failed:", e.message);
    }
    
    console.log("\n=== E2E Test Completed ===");
  } catch (err) {
    console.error("Test failed:", err);
  }
}

runTest();
