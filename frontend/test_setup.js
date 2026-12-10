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

async function setup() {
  try {
    const testUsername = process.env.E2E_USERNAME || 'super_admin_test';
    const testPassword = process.env.E2E_PASSWORD || 'password';
    console.log("1. Logging in using the account prepared by scripts/seed_test_account.go...");
    const loginRes = await apiCall('/login', 'POST', { username: testUsername, password: testPassword });
    const token = loginRes.token || loginRes.access_token;
    
    console.log("2. Creating School A (PAUD/TK)...");
    const schoolRes = await apiCall('/schools', 'POST', {
      name: 'Sekolah A',
      code: 'SCH-A',
      address: 'Jalan Pendidikan No. 1',
      principal_name: 'Bapak Kepala'
    }, token);
    
    // Check if new school has an ID
    // Some APIs return the created object in data
    let schoolId = schoolRes.data?.id || schoolRes.id || schoolRes?.school?.id;
    if (!schoolId) {
       // list schools to find it
       const schoolsList = await apiCall('/schools', 'GET', null, token);
       const schoolA = schoolsList.data.find(s => s.name === 'Sekolah A');
       schoolId = schoolA.id;
    }
    console.log("School A ID:", schoolId);

    console.log("4. Registering AdminiA...");
    try {
        await apiCall('/register', 'POST', { username: 'AdminiA', password: 'password', role: 'admin', school_id: schoolId });
    } catch (e) {
        console.log("AdminiA might already exist, continuing...");
    }

    console.log("5. Registering 1 Guru...");
    try {
        await apiCall('/register', 'POST', { username: 'GuruA', password: 'password', role: 'guru', school_id: schoolId });
    } catch (e) {
        console.log("GuruA might already exist, continuing...");
    }

    console.log("Setup completed successfully. Use AdminiA / password to log in.");
  } catch (err) {
    console.error("Setup failed:", err);
  }
}

setup();
