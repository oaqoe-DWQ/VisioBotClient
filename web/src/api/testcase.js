import request from './request'

// Create test case from task
export function createCaseFromTask(taskId, data) {
  return request.post(`/api/v1/testcases/from-task/${taskId}`, data)
}

// List test cases (using existing UI case API)
export function listTestCases(params = {}) {
  return request.get('/api/v1/uiagent/cases', { params })
}

// Get test case
export function getTestCase(id) {
  return request.get(`/api/v1/uiagent/cases/${id}`)
}

// Delete test case
export function deleteTestCase(id) {
  return request.delete(`/api/v1/uiagent/cases/${id}`)
}

// Execute test case (ADB replay)
export function executeTestCase(id, data) {
  return request.post(`/api/v1/testcases/${id}/execute`, data)
}
