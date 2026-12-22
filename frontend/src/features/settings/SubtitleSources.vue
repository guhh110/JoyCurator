<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import Button from '../../components/ui/Button.vue'
import type { SubtitleSourceDraft } from '../../model'
defineProps<{ sources: SubtitleSourceDraft[]; disabled: boolean }>()
defineEmits<{ test: [source: SubtitleSourceDraft] }>()
const names: Record<string, string> = { assrt: 'Assrt', opensubtitles: 'OpenSubtitles', subdl: 'SubDL' }
const links: Record<string, string> = { assrt: 'https://assrt.net/usercp.php', opensubtitles: 'https://www.opensubtitles.com/consumers', subdl: 'https://subdl.com/panel/api' }
</script>
<template>
  <div class="subtitle-sources">
    <h2>字幕源</h2>
    <details v-for="source in sources" :key="source.provider" :open="!source.hasKey">
      <summary><strong>{{ names[source.provider] }}</strong><span>{{ source.enabled ? '已启用' : source.hasKey ? '已配置' : '未配置' }}</span><ChevronDown :size="15" /></summary>
      <fieldset :disabled="disabled">
        <label class="source-checkbox"><input v-model="source.enabled" type="checkbox" :disabled="source.clearKey || !source.key.trim() && !source.hasKey" />启用</label>
        <label class="source-field">{{ source.provider === 'assrt' ? 'API Token' : 'API Key' }}<input v-model="source.key" type="password" autocomplete="off" :placeholder="source.hasKey ? '留空保留已保存凭据' : ''" /></label>
        <label v-if="source.hasKey" class="source-checkbox"><input v-model="source.clearKey" type="checkbox" @change="source.clearKey && (source.enabled = false)" />清除已保存凭据</label>
        <template v-if="source.provider === 'opensubtitles'">
          <label class="source-field">用户名（可选）<input v-model="source.username" autocomplete="off" /></label>
          <label class="source-field">密码<input v-model="source.password" type="password" autocomplete="new-password" :placeholder="source.hasPassword ? '留空保留已保存密码' : ''" /></label>
          <label v-if="source.hasPassword" class="source-checkbox"><input v-model="source.clearPassword" type="checkbox" @change="source.clearPassword && (source.username = '')" />清除账号密码</label>
        </template>
        <div class="source-actions"><a :href="links[source.provider]" target="_blank" rel="noreferrer">获取凭据</a><Button size="sm" :disabled="source.clearKey || !source.key.trim() && !source.hasKey" @click="$emit('test', source)">测试连接</Button></div>
      </fieldset>
    </details>
  </div>
</template>
<style scoped>
.subtitle-sources { display: grid; gap: 16px; min-width: 0; max-width: 780px; }
.subtitle-sources h2 { margin: 0 0 4px; font-size: 17px; line-height: 1.5; }
.subtitle-sources details { min-width: 0; border: 1px solid var(--line); border-radius: 10px; overflow: hidden; }
.subtitle-sources summary { display: flex; align-items: center; gap: 14px; padding: 22px 24px; list-style: none; cursor: pointer; }
.subtitle-sources summary::-webkit-details-marker { display: none; }
.subtitle-sources summary strong { min-width: 0; flex: 1; font-size: 14px; font-weight: 550; line-height: 1.5; }
.subtitle-sources summary span { flex: none; color: var(--muted); font-size: 12px; white-space: nowrap; }
.subtitle-sources summary svg { flex: none; color: var(--muted); transition: transform .15s; }
.subtitle-sources details[open] summary { border-bottom: 1px solid var(--line); background: #fcfbfe; }
.subtitle-sources details[open] summary svg { transform: rotate(180deg); }
.subtitle-sources fieldset { display: grid; gap: 22px; min-width: 0; margin: 0; padding: 24px; border: 0; }
.source-field { display: grid; gap: 8px; min-width: 0; font-size: 13px; font-weight: 500; line-height: 1.5; }
.source-field > input { width: 100%; min-width: 0; height: 42px; margin: 0 !important; padding: 8px 11px; font-size: 12px; }
.source-checkbox { display: flex; align-items: center; gap: 9px; margin: 0; font-size: 13px; font-weight: 450; line-height: 1.6; }
.source-checkbox input { width: 15px; height: 15px; margin: 0; flex: none; accent-color: var(--purple); }
.source-actions { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding-top: 16px; border-top: 1px solid var(--line); }
.source-actions a { font-size: 12px; line-height: 1.6; }
@media (max-width: 600px) {
  .subtitle-sources { gap: 14px; }
  .subtitle-sources summary { gap: 10px; padding: 16px; }
  .subtitle-sources fieldset { padding: 18px 16px; gap: 18px; }
  .source-field > input { height: 40px; }
  .source-actions { padding-top: 14px; }
}
</style>
