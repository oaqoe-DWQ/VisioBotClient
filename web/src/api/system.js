import request from './request'

/**
 * Get system info (version, adb path)
 * @returns {Promise} System info
 */
export function getSystemInfo() {
  return request({
    url: '/api/v1/system/config',
    method: 'get'
  })
}

/**
 * Update ADB configuration
 * @param {string} path - ADB directory path
 * @returns {Promise} Response
 */
export function updateADBConfig(path) {
  return request({
    url: '/api/v1/system/adb',
    method: 'put',
    data: { path }
  })
}

/**
 * Get ADB path from system environment
 * @returns {Promise} ADB environment info
 */
export function getADBEnvPath() {
  return request({
    url: '/api/v1/system/adb/env',
    method: 'get'
  })
}
