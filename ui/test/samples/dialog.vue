<template>
  <div v-show="visible" class="dialog" @keydown.esc="$emit('close')">
    <header :style="{ width: width + 'px' }">
      <strong>{{ title }}</strong>
      <button type="button" :disabled="saving" @click="close">关闭</button>
    </header>
    <form @submit.prevent="submit">
      <label v-for="field in fields" :key="field.name">
        {{ field.label }}
        <input v-model="form[field.name]" :type="field.type" />
      </label>
      <p v-if="error" class="error" v-html="error"></p>
      <p v-else>填好后点保存</p>
    </form>
  </div>
</template>

<script>
import { request } from '../api'

export default {
  name: 'EditDialog',
  props: { title: { type: String, default: '编辑' }, visible: Boolean, width: { type: Number, default: 480 } },
  data() {
    return { form: {}, saving: false, error: null }
  },
  computed: {
    fields() { return Object.keys(this.form).map((name) => ({ name, label: name, type: 'text' })) },
  },
  methods: {
    close() { this.$emit('close') },
    async submit() {
      this.saving = true
      try {
        const { data } = await request.post('/save', this.form)
        this.$emit('saved', data)
      } catch (e) {
        this.error = e.message
      } finally {
        this.saving = false
      }
    },
  },
}
</script>

<style>
.dialog {
  position: fixed;
  top: 20%;
  border: 1px solid var(--line, #333);
}
.dialog > header strong { font-weight: 600; }
#app .error { color: red; }
@media (max-width: 600px) {
  .dialog { width: calc(100% - 32px); }
}
</style>
