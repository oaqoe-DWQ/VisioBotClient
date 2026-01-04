import request from './request'

// Create task
export function createTask(data) {
  return request.post('/api/v1/tasks', data)
}

// List all tasks
export function listTasks() {
  return request.get('/api/v1/tasks')
}

// Get task by ID
export function getTask(id) {
  return request.get(`/api/v1/tasks/${id}`)
}

// Run task
export function runTask(id) {
  return request.post(`/api/v1/tasks/${id}/run`)
}

// Step task (execute single step)
export function stepTask(id) {
  return request.post(`/api/v1/tasks/${id}/step`)
}

// Stop task
export function stopTask(id) {
  return request.post(`/api/v1/tasks/${id}/stop`)
}

// Get task artifacts
export function getArtifacts(id) {
  return request.get(`/api/v1/tasks/${id}/artifacts`)
}
