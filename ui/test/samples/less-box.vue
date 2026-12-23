<template>
  <div class="box" @click="open = !open">{{ open ? '收起' : '展开' }}</div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

const open = ref<boolean>(false)
</script>

<style lang="less" scoped>
@gap: 8px;
// 盒子
.box {
  padding: @gap * 2;
  &:hover { color: fade(#1677ff, 80%); }
  .icon { .size(16px); }
}
</style>
