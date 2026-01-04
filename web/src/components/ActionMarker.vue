<template>
  <div class="action-marker">
    <svg viewBox="0 0 1000 1000" preserveAspectRatio="none" class="marker-svg">
      <!-- Tap / Double Tap / Long Press point -->
      <template v-if="point">
        <circle
          :cx="point.x"
          :cy="point.y"
          r="22"
          class="marker-ring"
        />
        <circle
          :cx="point.x"
          :cy="point.y"
          r="10"
          class="marker-point"
        />
      </template>

      <!-- Swipe arrow -->
      <template v-if="line">
        <defs>
          <marker
            id="arrow-head"
            markerWidth="10"
            markerHeight="10"
            refX="5"
            refY="5"
            orient="auto"
          >
            <path d="M0,0 L10,5 L0,10 z" class="marker-arrow-head" />
          </marker>
        </defs>
        <line
          :x1="line.from.x"
          :y1="line.from.y"
          :x2="line.to.x"
          :y2="line.to.y"
          class="marker-line"
          marker-end="url(#arrow-head)"
        />
      </template>
    </svg>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  step: {
    type: Object,
    required: true
  }
})

function toSvgCoord(v) {
  if (v == null) return null
  // 0-1 ratio
  if (v >= 0 && v <= 1) return v * 1000
  // 0-1000 relative
  if (v > 1 && v <= 1000) return v
  // otherwise not supported for overlay
  return null
}

const point = computed(() => {
  const s = props.step || {}
  const action = (s.action || '').toLowerCase()
  if (!['tap', 'double_tap', 'long_press'].includes(action)) return null

  const p = s.params || {}
  const x = toSvgCoord(p.x)
  const y = toSvgCoord(p.y)
  if (x == null || y == null) return null
  return { x, y }
})

const line = computed(() => {
  const s = props.step || {}
  const action = (s.action || '').toLowerCase()
  if (action !== 'swipe') return null

  const p = s.params || {}
  const fromX = toSvgCoord(p.from_x)
  const fromY = toSvgCoord(p.from_y)
  const toX = toSvgCoord(p.to_x)
  const toY = toSvgCoord(p.to_y)
  if (fromX == null || fromY == null || toX == null || toY == null) return null
  return {
    from: { x: fromX, y: fromY },
    to: { x: toX, y: toY }
  }
})
</script>

<style scoped>
.action-marker {
  position: absolute;
  inset: 0;
}

.marker-svg {
  width: 100%;
  height: 100%;
}

.marker-ring {
  fill: rgba(64, 158, 255, 0.1);
  stroke: rgba(64, 158, 255, 0.8);
  stroke-width: 2;
}

.marker-point {
  fill: #409eff;
}

.marker-line {
  stroke: #67c23a;
  stroke-width: 4;
}

.marker-arrow-head {
  fill: #67c23a;
}
</style>
