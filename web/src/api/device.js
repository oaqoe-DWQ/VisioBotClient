import request from './request'

// List all devices
export function listDevices() {
  return request.get('/api/v1/devices')
}

// Get device by serial
export function getDevice(serial) {
  return request.get(`/api/v1/devices/${serial}`)
}

// Connect to device
export function connectDevice(serial, options) {
  return request.post(`/api/v1/devices/${serial}/connect`, options)
}

// Enable TCP/IP on device
export function enableTCPIP(serial, port) {
  return request.post(`/api/v1/devices/${serial}/enable_tcpip`, { port })
}

// Connect to remote device via TCP/IP
export function connectRemoteDevice(address) {
  return request.post('/api/v1/devices/remote/connect', { address })
}

// Update device display name
export function updateDeviceName(serial, name) {
  return request.post(`/api/v1/devices/${serial}/name`, { name })
}
