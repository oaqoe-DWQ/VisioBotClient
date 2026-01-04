<template>
  <div class="image-gallery">
    <div class="main-preview" v-if="activeItem">
      <div class="image-wrapper">
        <img
          class="preview-image"
          :src="`data:image/png;base64,${activeItem.screenshot}`"
          alt="Screenshot"
        />
        <ActionMarker
          v-if="activeItem.step"
          class="marker-overlay"
          :step="activeItem.step"
        />
      </div>
      <div class="preview-meta">
        <el-tag size="small" type="primary">Step {{ activeItem.step.index }}</el-tag>
        <span class="meta-time" v-if="activeItem.step.start_time">
          {{ formatDate(activeItem.step.start_time) }}
        </span>
      </div>
    </div>
    <el-empty v-else description="No screenshots" />

    <div v-if="items.length" class="thumb-strip">
      <div
        v-for="(item, idx) in items"
        :key="item.step.index"
        class="thumb-item"
        :class="{ active: idx === activeIndex }"
        @click="setActive(idx)"
      >
        <img
          class="thumb-image"
          :src="`data:image/png;base64,${item.screenshot}`"
          alt="Screenshot thumb"
        />
        <div class="thumb-label">#{{ item.step.index }}</div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import ActionMarker from '@/components/ActionMarker.vue'

const props = defineProps({
  steps: {
    type: Array,
    default: () => []
  },
  // prefer to open gallery at a specific step index
  initialStepIndex: {
    type: Number,
    default: null
  }
})

const activeIndex = ref(0)

const items = computed(() => {
  const list = []
  for (const step of props.steps || []) {
    if (step && step.screenshot) {
      list.push({ step, screenshot: step.screenshot })
    }
  }
  return list
})

const activeItem = computed(() => {
  if (!items.value.length) return null
  if (activeIndex.value < 0 || activeIndex.value >= items.value.length) {
    return items.value[0]
  }
  return items.value[activeIndex.value]
})

function setActive(idx) {
  if (idx >= 0 && idx < items.value.length) {
    activeIndex.value = idx
  }
}

function formatDate(dateStr) {
  if (!dateStr) return ''
  return new Date(dateStr).toLocaleString()
}

// When initialStepIndex changes (or steps loaded), move active item to that step
watch(
  () => [props.initialStepIndex, items.value.length],
  () => {
    if (!items.value.length) return
    if (props.initialStepIndex == null) {
      // default to last screenshot
      activeIndex.value = items.value.length - 1
      return
    }
    const idx = items.value.findIndex(i => i.step.index === props.initialStepIndex)
    if (idx >= 0) {
      activeIndex.value = idx
    }
  },
  { immediate: true }
)
</script>

<style scoped>
.image-gallery {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.main-preview {
  border-radius: 8px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.image-wrapper {
  position: relative;
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.preview-image {
  max-width: 100%;
  max-height: calc(85vh - 180px);
  width: auto;
  height: auto;
  object-fit: contain;
  display: block;
}

.marker-overlay {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.preview-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 4px;
}

.meta-time {
  font-size: 12px;
  color: #909399;
}

.thumb-strip {
  display: flex;
  gap: 8px;
  overflow-x: auto;
}

.thumb-item {
  flex: 0 0 auto;
  width: 80px;
  cursor: pointer;
  border-radius: 6px;
  overflow: hidden;
  border: 1px solid transparent;
}

.thumb-item.active {
  border-color: #409eff;
}

.thumb-image {
  width: 100%;
  display: block;
}

.thumb-label {
  text-align: center;
  font-size: 12px;
  padding: 2px 0;
  background: rgba(0, 0, 0, 0.6);
  color: #fff;
}
</style>
