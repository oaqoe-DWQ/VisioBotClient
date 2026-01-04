import request from './request'

/**
 * Get Qiniu configuration
 * @returns {Promise} Qiniu configuration
 */
export function getQiniuConfig() {
  return request({
    url: '/api/v1/qiniu',
    method: 'get'
  })
}

/**
 * Update Qiniu configuration
 * @param {Object} config - Qiniu configuration object
 * @returns {Promise} Updated configuration
 */
export function updateQiniuConfig(config) {
  return request({
    url: '/api/v1/qiniu',
    method: 'put',
    data: config
  })
}

