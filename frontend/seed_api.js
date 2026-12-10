const API_URL = 'http://127.0.0.1:8001/api/v1';

async function request(method, path, body = null, token = null) {
    const headers = {
        'Content-Type': 'application/json',
    };
    if (token) headers['Authorization'] = `Bearer ${token}`;

    const res = await fetch(`${API_URL}${path}`, {
        method,
        headers,
        body: body ? JSON.stringify(body) : null
    });

    const data = await res.json().catch(() => null);
    if (!res.ok) {
        throw new Error(`API Error ${res.status} on ${method} ${path}: ${JSON.stringify(data)}`);
    }
    return data;
}

async function run() {
    try {
        console.log("1. Registering super admin...");
        try {
            await request('POST', '/register', { username: 'superadmin2', password: 'password123', role: 'super_admin' });
        } catch (e) { console.log(e.message); } // ignore if exist

        console.log("2. Login super admin...");
        const { token: superToken } = await request('POST', '/login', { username: 'superadmin2', password: 'password123' });

        console.log("3. Create School TK Muslimat...");
        let schoolId;
        try {
            const schoolRes = await request('POST', '/schools', { name: "TK Muslimat", npsn: "12345678", address: "Jl. Bebas" }, superToken);
            schoolId = schoolRes.data.id;
        } catch (e) {
            console.log("School might exist, fetching...");
            const schools = await request('GET', '/schools?offset=0&limit=10', null, superToken);
            schoolId = schools.data.find(s => s.name === "TK Muslimat")?.id || schools.data[0].id;
        }

        console.log("4. Register Teacher Ita...");
        try {
            await request('POST', '/register', { username: 'ita2', password: 'password123', role: 'wali_kelas', school_id: schoolId }, superToken);
        } catch (e) { console.log(e.message); }

        console.log("5. Login Teacher Ita...");
        const { token: itaToken } = await request('POST', '/login', { username: 'ita2', password: 'password123' });

        console.log("6. Get Teacher ID...");
        const me = await request('GET', '/me', null, itaToken);
        const itaId = me.data.id;

        console.log("7. Create Academic Year and Semester...");
        // Just using backend directly requires this too. Since ita is just wali_kelas, maybe we need super_admin for academics
        const acYear = await request('POST', '/academic-years', { name: "2024/2025" }, superToken).catch(async () => {
            const ls = await request('GET', '/academic-years', null, superToken);
            return { data: ls.data.find(x => x.name === "2024/2025") || ls.data[0] };
        });
        const sem = await request('POST', '/semesters', { name: "Ganjil", is_active: true }, superToken).catch(async () => {
            const ls = await request('GET', '/semesters', null, superToken);
            return { data: ls.data.find(x => x.name === "Ganjil") || ls.data[0] };
        });

        console.log("8. Create Classes...");
        let kKecilId, kBesarId;
        try {
            const ck1 = await request('POST', '/classes', { name: "Kelas Kecil", level: "TK A", school_id: schoolId, homeroom_teacher_id: itaId }, superToken);
            kKecilId = ck1.data.id;
        } catch (e) {
            const cls = await request('GET', '/classes?offset=0&limit=10', null, superToken);
            kKecilId = cls.data.find(c => c.name === "Kelas Kecil")?.id;
        }

        try {
            const ck2 = await request('POST', '/classes', { name: "Kelas Besar", level: "TK B", school_id: schoolId }, superToken);
            kBesarId = ck2.data.id;
        } catch (e) {
            const cls = await request('GET', '/classes?offset=0&limit=10', null, superToken);
            kBesarId = cls.data.find(c => c.name === "Kelas Besar")?.id;
        }

        console.log("9. Create 15 Students...");
        for (let i = 1; i <= 15; i++) {
            try {
                await request('POST', '/students', {
                    nama: `Siswa Tk Kecil ${i}`, nis: `100${i}`, nisn: `000${i}`, tempat_lahir: "Kota",
                    tanggal_lahir: new Date().toISOString(), agama: "Islam", jenis_kelamin: "L",
                    status: "active", class_id: kKecilId, school_id: schoolId
                }, superToken);
            } catch (e) {
                // ignore duplicate NIS/NISN errors
            }
        }

        console.log("10. Create Subjects...");
        const bArab = await request('POST', '/subjects', { title: "Bahasa Arab", author: "Pusat", subject_type: "general" }, superToken);
        const math = await request('POST', '/subjects', { title: "Matematika", author: "Pusat", subject_type: "general" }, superToken);
        const bIng = await request('POST', '/subjects', { title: "Bahasa Inggris", author: "Pusat", subject_type: "general" }, superToken);

        // Sub-items for B. Arab
        await request('POST', '/subjects', { title: "mengenal Angka 1 sampai 10", author: "Pusat", parent_id: bArab.data.id, subject_type: "general" }, superToken);
        await request('POST', '/subjects', { title: "mampu berhitung angka 1 sampai 10", author: "Pusat", parent_id: bArab.data.id, subject_type: "general" }, superToken);
        await request('POST', '/subjects', { title: "Mengenal Anggota Tubuh denga bahasa arab", author: "Pusat", parent_id: bArab.data.id, subject_type: "general" }, superToken);

        console.log("11. Create Assessment Group MULOK for Kelas Kecil...");
        const mulok = await request('POST', '/assessment-groups', { name: "MULOK", class_id: kKecilId, school_id: schoolId }, superToken);

        console.log("12. Assign Subjects to MULOK...");
        await request('PUT', `/assessment-groups/${mulok.data.id}/subjects`, { book_ids: [bArab.data.id, math.data.id, bIng.data.id] }, superToken);

        console.log("Done! Backend is hit with API correctly.");

    } catch (e) {
        console.error(e);
    }
}

run();
