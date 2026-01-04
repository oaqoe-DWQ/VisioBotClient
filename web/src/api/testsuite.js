import request from './request'

// Execute a test suite (run multiple cases)
export function executeTestSuite(data) {
  return request.post('/api/v1/test-suites/execute', data)
}

// Create a suite
export function createTestSuite(data) {
  return request.post('/api/v1/test-suites', data)
}

// List suites
export function listTestSuites(params = {}) {
  return request.get('/api/v1/test-suites', { params })
}

// Get suite
export function getTestSuite(id) {
  return request.get(`/api/v1/test-suites/${id}`)
}

// Update suite
export function updateTestSuite(id, data) {
  return request.put(`/api/v1/test-suites/${id}`, data)
}

// Delete suite
export function deleteTestSuite(id) {
  return request.delete(`/api/v1/test-suites/${id}`)
}

// Add case to suite
export function addCaseToSuite(id, caseId) {
  return request.post(`/api/v1/test-suites/${id}/add-case`, { case_id: caseId })
}

// Remove case from suite
export function removeCaseFromSuite(id, caseId) {
  return request.post(`/api/v1/test-suites/${id}/remove-case`, { case_id: caseId })
}

// Execute suite by id
export function executeSuiteById(id, data) {
  return request.post(`/api/v1/test-suites/${id}/execute`, data)
}


