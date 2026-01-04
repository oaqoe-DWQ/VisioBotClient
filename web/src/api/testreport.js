import request from './request'

// List test reports
export function listTestReports(params = {}) {
  return request.get('/api/v1/test-reports', { params })
}

// Get test report
export function getTestReport(id) {
  return request.get(`/api/v1/test-reports/${id}`)
}

// Delete test report
export function deleteTestReport(id) {
  return request.delete(`/api/v1/test-reports/${id}`)
}

// Stop test report execution
export function stopTestReport(id) {
  return request.post(`/api/v1/test-reports/${id}/stop`)
}
