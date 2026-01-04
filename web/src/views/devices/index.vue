<template>
  <div class="devices-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ t('devices.title') }}</span>
          <div class="card-actions">
            <el-button @click="showRemoteDialog = true">
              {{ t('devices.connectRemote') }}
            </el-button>
            <el-button type="primary" @click="refreshDevices" :loading="loading">
              <el-icon><Refresh /></el-icon>
              {{ t('common.refresh') }}
            </el-button>
          </div>
        </div>
      </template>
      
      <el-table :data="devices" v-loading="loading" style="width: 100%">
        <el-table-column prop="serial" :label="t('devices.serial')" width="180" />
        <el-table-column prop="model" :label="t('devices.model')" width="180">
          <template #default="{ row }">
            <span>{{ row.model || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('devices.name')" width="220">
          <template #default="{ row }">
            <el-input
              size="small"
              v-model="row.name"
              :placeholder="t('devices.namePlaceholder')"
              :disabled="savingNames[row.serial]"
              @change="(val) => handleUpdateName(row, val)"
            />
          </template>
        </el-table-column>
        <el-table-column prop="platform" :label="t('devices.platform')" width="120" />
        <el-table-column prop="status" :label="t('devices.status')" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'online' ? 'success' : 'danger'">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="driver_type" :label="t('devices.driver')" width="120">
          <template #default="{ row }">
            <el-tag v-if="row.driver_type" type="info">{{ row.driver_type }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="screen_size" :label="t('devices.screenSize')" width="150">
          <template #default="{ row }">
            <span v-if="row.screen_size">
              {{ row.screen_size.width }} x {{ row.screen_size.height }}
            </span>
          </template>
        </el-table-column>
        <el-table-column :label="t('devices.uia2')" width="80">
          <template #default="{ row }">
            <el-icon v-if="row.uia2_ready" color="#67C23A"><Check /></el-icon>
            <el-icon v-else color="#F56C6C"><Close /></el-icon>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="380">
          <template #default="{ row }">
            <el-space :wrap="false">
              <el-button size="small" @click="connectDevice(row.serial, false)">
                {{ t('devices.connectAdb') }}
              </el-button>
              <el-button size="small" type="primary" @click="connectDevice(row.serial, true)">
                {{ t('devices.connectComposite') }}
              </el-button>
              <el-button size="small" type="warning" @click="openTcpipDialog(row.serial)">
                {{ t('devices.enableTcpip') }}
              </el-button>
            </el-space>
          </template>
        </el-table-column>
      </el-table>

      <!-- Enable TCP/IP Dialog -->
      <el-dialog v-model="showTcpipDialog" :title="t('devices.enableTcpipTitle')" width="400px">
        <el-form :model="tcpipForm" label-width="120px">
          <el-form-item :label="t('devices.serial')">
            <el-input v-model="tcpipForm.serial" disabled />
          </el-form-item>
          <el-form-item :label="t('devices.port')">
            <el-input-number v-model="tcpipForm.port" :min="1024" :max="65535" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="showTcpipDialog = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="handleEnableTCPIP" :loading="tcpipLoading">
            {{ t('common.enable') }}
          </el-button>
        </template>
      </el-dialog>

      <!-- Connect Remote Device Dialog -->
      <el-dialog v-model="showRemoteDialog" :title="t('devices.connectRemoteTitle')" width="400px">
        <el-form :model="remoteForm" label-width="120px">
          <el-form-item :label="t('common.address')" required>
            <el-input v-model="remoteForm.address" :placeholder="t('devices.addressPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="showRemoteDialog = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="handleConnectRemote" :loading="remoteLoading">
            {{ t('common.connect') }}
          </el-button>
        </template>
      </el-dialog>
    </el-card>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { listDevices, connectDevice as connectDeviceApi, enableTCPIP, connectRemoteDevice, updateDeviceName } from '@/api/device'

const { t } = useI18n()

const devices = ref([])
const loading = ref(false)
const savingNames = reactive({})

// TCP/IP dialog state
const showTcpipDialog = ref(false)
const tcpipLoading = ref(false)
const tcpipForm = reactive({
  serial: '',
  port: 5555,
})

// Remote connect dialog state
const showRemoteDialog = ref(false)
const remoteLoading = ref(false)
const remoteForm = reactive({
  address: '',
})

async function refreshDevices() {
  loading.value = true
  try {
    const res = await listDevices()
    devices.value = (res.devices || []).map((d) => ({
      name: d.name || d.model || d.serial,
      ...d,
    }))
  } catch (e) {
    ElMessage.error(e.message || t('devices.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function connectDevice(serial, composite) {
  try {
    const res = await connectDeviceApi(serial, { composite })
    ElMessage.success(res.message || t('devices.connectSuccess'))
    await refreshDevices()
  } catch (e) {
    ElMessage.error(e.message || t('devices.connectFailed'))
  }
}

function openTcpipDialog(serial) {
  tcpipForm.serial = serial
  tcpipForm.port = 5555
  showTcpipDialog.value = true
}

async function handleEnableTCPIP() {
  if (!tcpipForm.serial) return
  tcpipLoading.value = true
  try {
    await enableTCPIP(tcpipForm.serial, tcpipForm.port)
    ElMessage.success(t('devices.tcpipEnabled'))
    showTcpipDialog.value = false
  } catch (e) {
    ElMessage.error(e.message || t('devices.tcpipFailed'))
  } finally {
    tcpipLoading.value = false
  }
}

async function handleConnectRemote() {
  if (!remoteForm.address) {
    ElMessage.warning(t('devices.enterRemoteAddress'))
    return
  }
  remoteLoading.value = true
  try {
    await connectRemoteDevice(remoteForm.address)
    ElMessage.success(t('devices.remoteConnected'))
    showRemoteDialog.value = false
    await refreshDevices()
  } catch (e) {
    ElMessage.error(e.message || t('devices.remoteConnectFailed'))
  } finally {
    remoteLoading.value = false
  }
}

async function handleUpdateName(row, value) {
  const name = (value || '').trim()
  if (!row?.serial) return
  savingNames[row.serial] = true
  try {
    await updateDeviceName(row.serial, name)
    ElMessage.success(t('devices.updateNameSuccess'))
  } catch (e) {
    ElMessage.error(e.message || t('devices.updateNameFailed'))
    await refreshDevices()
  } finally {
    savingNames[row.serial] = false
  }
}

onMounted(() => {
  refreshDevices()
})
</script>

<style scoped>
.devices-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-actions {
  display: flex;
  gap: 8px;
}
</style>
