import request from './request'

// Run UI agent task
export function runUIAgent(data) {
  return request.post('/api/v1/uiagent/run', data)
}

// Step UI agent (execute single step)
export function stepUIAgent(data) {
  return request.post('/api/v1/uiagent/step', data)
}

/**
 * List UI agent tasks with optional pagination and filters.
 * 
 * @param {Object} params
 * @param {number} [params.page]       Page number (1-based)
 * @param {number} [params.page_size]  Page size
 * @param {string} [params.keyword]    Fuzzy search on user prompt
 * @param {string} [params.device_id]  Filter by device ID
 * @param {string} [params.status]     Filter by status
 */
export function listUIAgentTasks(params = {}) {
  return request.get('/api/v1/uiagent/tasks', { params })
}

// Get UI agent task by ID
export function getUIAgentTask(taskId) {
  return request.get(`/api/v1/uiagent/tasks/${taskId}`)
}

// Stop UI agent task
export function stopUIAgentTask(taskId) {
  return request.post(`/api/v1/uiagent/tasks/${taskId}/stop`)
}

