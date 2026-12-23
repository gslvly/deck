<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Member } from './types'

const props = defineProps<{ members: Member[]; title?: string }>()
const emit = defineEmits<{ (e: 'pick', id: number): void }>()

const keyword = ref('')
const LIMIT = 50
// 名字里带关键字的，最多 50 个
const shown = computed(() => props.members.filter((m) => m.name.includes(keyword.value)).slice(0, LIMIT))

async function pick(member: Member) {
  if (member.disabled) return
  await save(`/api/members/${member.id}`)
  emit('pick', member.id)
}
</script>

<template>
  <!-- 成员列表 -->
  <section class="members" :class="{ 'is-empty': !shown.length, busy: loading }" style="margin: 0 8px">
    <h2 v-if="title">{{ title }}（{{ shown.length }}）</h2>
    <input v-model.trim="keyword" type="text" placeholder="找人" />
    <ul>
      <li v-for="(member, i) in shown" :key="member.id" @click.stop="pick(member); keyword = ''">
        <slot name="item" :index="i + 1">{{ member.name || '没有名字' }}</slot>
      </li>
    </ul>
    <Pager v-else #default="{ page }" :total="members.length">第 {{ page }} 页&nbsp;</Pager>
  </section>
</template>

<style scoped lang="scss">
$gap: 8px;
.members {
  display: flex;
  color: #d4d4d4; // 和正文一样
  &.is-empty { opacity: 0.5 !important; }
  li:hover { background: rgba(255, 255, 255, 0.1); padding: $gap; }
}
</style>
