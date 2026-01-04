import request from './request'
import { useExecutorStore } from '@/stores/executor'

// List all models
export function listModels() {
  return request.get('/api/v1/models')
}

// Get model by id
export function getModel(id) {
  return request.get(`/api/v1/models/${id}`)
}

// Get default model
export function getDefaultModel() {
  return request.get('/api/v1/models/default')
}

// Create a new model
export function createModel(data) {
  return request.post('/api/v1/models', data)
}

// Update a model
export function updateModel(id, data) {
  return request.put(`/api/v1/models/${id}`, data)
}

// Delete a model
export function deleteModel(id) {
  return request.delete(`/api/v1/models/${id}`)
}

// Test connection (connectivity test)
export function testConnection(id) {
  return request.post(`/api/v1/models/${id}/test/connection`)
}

// Test request (simple API request test)
export function testRequest(id) {
  return request.post(`/api/v1/models/${id}/test/request`)
}

// Debug chat with streaming response
export function debugChat(id, message) {
  const executorStore = useExecutorStore()
  if (!executorStore.port || !executorStore.token) {
    return Promise.reject(new Error('Executor not connected'))
  }
  
  return fetch(`http://127.0.0.1:${executorStore.port}/api/v1/models/${id}/debug`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Executor-Token': executorStore.token
    },
    body: JSON.stringify({ message })
  })
}

// Set default model
export function setDefaultModel(id) {
  return request.post(`/api/v1/models/${id}/default`)
}

