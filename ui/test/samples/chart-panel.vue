<script lang="ts">
export interface Point { x: number; y: number }
export type Scale = 'linear' | 'log'
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'

const { points = [], scale = 'linear' } = defineProps<{ points?: Point[]; scale?: Scale }>()
const canvas = shallowRef<HTMLCanvasElement | null>(null)
let frame = 0

function draw() {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx) return
  ctx.clearRect(0, 0, ctx.canvas.width, ctx.canvas.height)
  for (const { x, y } of points) {
    ctx.fillRect(x, scale === 'log' ? Math.log10(y) : y, 2, 2)
  }
}

watch(() => points.length, () => {
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(draw)
}, { immediate: true })
onMounted(draw)
onBeforeUnmount(() => cancelAnimationFrame(frame))
</script>

<template>
  <figure class="chart">
    <canvas ref="canvas" width="640" height="360" />
    <figcaption>
      <template v-if="points.length > 0">共 {{ points.length }} 个点，最高 {{ Math.max(...points.map((p) => p.y)) }}</template>
      <template v-else>没有数据</template>
    </figcaption>
    <component :is="scale === 'log' ? LogAxis : LinearAxis" v-bind="$attrs" @change="(v: Scale) => $emit('scale', v)" />
  </figure>
</template>

<style scoped>
.chart { margin: 0; padding: 12px 16px; }
.chart canvas { width: 100%; image-rendering: pixelated; }
.chart figcaption::before { content: '图'; color: #9cdcfe; }
.chart :deep(.axis) { font: 12px/1.5 sans-serif; }
</style>
