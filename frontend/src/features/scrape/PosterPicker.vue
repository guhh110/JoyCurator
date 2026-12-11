<script setup lang="ts">
import { ref } from 'vue'
import { Check, ChevronDown, Expand, Folder, Star } from '@lucide/vue'
import Modal from '../../components/Modal.vue'
import Button from '../../components/ui/Button.vue'
import EliText from '../../components/ui/EliText.vue'
import type { PosterChoice } from '../../model'

defineProps<{ choices: PosterChoice[]; busy: boolean }>()
const enlarged = ref('')
const languages = new Intl.DisplayNames(['zh-CN'], { type: 'language' })
</script>

<template>
  <div v-if="choices.length" class="poster-picker">
    <details v-for="choice in choices" :key="choice.id" class="poster-group" :open="!choice.skipped">
      <summary class="poster-heading">
        <img class="poster-current" :src="`https://image.tmdb.org/t/p/w92${choice.selected}`" alt="" loading="lazy" />
        <span class="poster-heading-text"><strong>{{ choice.title }}</strong><span>{{ choice.candidates.length }} 张海报<span v-if="choice.skipped"> · 保留已有</span></span></span>
        <ChevronDown :size="16" class="poster-chevron" aria-hidden="true" />
      </summary>
      <div class="poster-content">
      <div class="poster-grid" role="radiogroup" :aria-label="choice.title">
        <div v-for="image in choice.candidates" :key="image.path" class="poster-card" :class="{ selected: choice.selected === image.path, disabled: busy || choice.skipped }">
          <label>
            <input v-model="choice.selected" type="radio" :name="choice.id" :value="image.path" :disabled="busy || choice.skipped" :aria-label="`${choice.title} ${image.language || '无文字'} ${image.path}`" />
            <span class="poster-image"><img :src="`https://image.tmdb.org/t/p/w185${image.path}`" alt="" loading="lazy" /><span v-if="choice.selected === image.path" class="poster-selected"><Check :size="12" :stroke-width="3" />已选</span></span>
            <span class="poster-meta"><span>{{ image.language ? languages.of(image.language) : '无文字' }}</span><span v-if="image.score > 0" class="poster-score"><Star :size="11" />{{ image.score.toFixed(1) }}</span></span>
          </label>
          <Button class="poster-preview" variant="ghost" size="sm" icon :aria-label="`查看${choice.title}大图`" title="查看大图" @click="enlarged = image.path"><Expand :size="14" /></Button>
        </div>
      </div>
      <details class="poster-targets"><summary><Folder :size="13" />输出位置</summary><div><EliText v-for="target in choice.targets" :key="target" :text="target" ellipsis="start" /></div></details>
      </div>
    </details>
  </div>
  <Modal v-if="enlarged" title="海报预览" wide @close="enlarged = ''"><img class="poster-enlarged" :src="`https://image.tmdb.org/t/p/original${enlarged}`" alt="海报大图" /></Modal>
</template>

<style scoped>
.poster-picker { --poster-accent:var(--accent,var(--purple));display:grid;gap:12px;padding:18px;min-width:0; }
.poster-group { min-width:0;border:1px solid var(--line);border-radius:10px;background:#fff;overflow:hidden; }
.poster-heading { display:flex;align-items:center;gap:12px;padding:12px 16px;cursor:pointer;list-style:none;transition:background .15s; }
.poster-heading::-webkit-details-marker,.poster-targets>summary::-webkit-details-marker { display:none; }
.poster-heading:hover { background:#f8faf9; }
.poster-current { width:28px;height:40px;object-fit:cover;border-radius:3px;background:#f0f3f2;flex:none; }
.poster-heading-text { display:grid;gap:3px;min-width:0; }
.poster-heading-text strong { font-size:13px;font-weight:600;color:var(--ink,#333543); }
.poster-heading-text>span { font-size:11px;color:var(--muted); }
.poster-chevron { margin-left:auto;color:var(--muted);transition:transform .15s; }
.poster-group[open]>.poster-heading .poster-chevron { transform:rotate(180deg); }
.poster-content { padding:0 14px 12px; }
.poster-grid { display:grid;grid-template-columns:repeat(auto-fill,minmax(112px,136px));gap:14px;max-height:440px;overflow:auto;padding:4px 2px; }
.poster-card { position:relative;min-width:0; }
.poster-card label { display:block;position:relative;margin:0;cursor:pointer; }
.poster-card.disabled label { cursor:default; }
.poster-card input[type='radio'] { position:absolute;opacity:0;width:1px;height:1px;min-height:0;padding:0;margin:0;border:0; }
.poster-image { display:block;position:relative;border:2px solid transparent;border-radius:8px;overflow:hidden;background:#eef1ef;transition:border-color .15s,box-shadow .15s; }
.poster-card:not(.disabled) label:hover .poster-image { border-color:#c4cec9; }
.poster-card.selected .poster-image,.poster-card.selected label:hover .poster-image { border-color:var(--poster-accent);box-shadow:0 0 0 2px color-mix(in srgb,var(--poster-accent) 12%,transparent); }
.poster-card input:focus-visible+.poster-image { outline:3px solid #b8adeb;outline-offset:2px; }
.poster-image>img { display:block;width:100%;aspect-ratio:2/3;object-fit:cover; }
.poster-selected { position:absolute;bottom:7px;left:7px;display:flex;align-items:center;gap:4px;padding:4px 6px;border-radius:5px;background:var(--poster-accent);color:#fff;font-size:10px;font-weight:600;line-height:1; }
.poster-meta { display:flex;align-items:center;justify-content:space-between;gap:6px;min-height:28px;padding:3px 3px 0;font-size:11px;font-weight:400;color:var(--muted); }
.poster-score { display:inline-flex;align-items:center;gap:3px;font-variant-numeric:tabular-nums; }
.poster-score>svg { color:#b49350; }
.poster-preview.ui-button { position:absolute;top:8px;right:8px;width:26px;height:26px;min-height:26px;border:0;border-radius:6px;background:#172520b8;color:#fff;opacity:0;transition:opacity .15s,background .15s; }
.poster-card:hover .poster-preview,.poster-card:focus-within .poster-preview { opacity:1; }
.poster-preview.ui-button:hover { background:#172520; }
.poster-targets { min-width:0;margin-top:10px;color:var(--muted);font-size:11px; }
.poster-targets>summary { display:inline-flex;align-items:center;gap:6px;cursor:pointer;list-style:none;padding:4px 0; }
.poster-targets>div { display:grid;gap:5px;min-width:0;margin-top:6px;padding:9px 10px;border-radius:6px;background:#f7f9f8; }
.poster-enlarged { display:block;max-width:100%;max-height:75vh;margin:auto;object-fit:contain; }
@media(hover:none) { .poster-preview.ui-button { opacity:1; } }
@media(max-width:600px) { .poster-picker { padding:14px;gap:10px; }.poster-heading { padding:10px 12px; }.poster-content { padding:0 10px 10px; }.poster-grid { grid-template-columns:repeat(auto-fill,minmax(96px,1fr));gap:10px; }.poster-card { max-width:144px; } }
</style>
