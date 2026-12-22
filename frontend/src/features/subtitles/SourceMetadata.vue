<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { PoolResource } from './useSubtitleWorkflow'
import EliText from '../../components/ui/EliText.vue'
import Button from '../../components/ui/Button.vue'
import SubtitleRelease from './SubtitleRelease.vue'
import { bytes } from '../../api'
const props=defineProps<{resource:PoolResource;busy:boolean}>()
defineEmits<{fetch:[]}>()
const filter=ref('')
watch(()=>props.resource.id,()=>{filter.value=''})
const metadata=computed(()=>props.resource.candidate.metadata)
type Value=string|number|boolean|null
function rows(values:[string,Value][]){return values.filter((item)=>item[1]!==null&&item[1]!=='').map(([label,value])=>({label,value:typeof value==='boolean'?(value?'是':'否'):String(value)}))}
const information=computed(()=>{
 const a=metadata.value.assrt,o=metadata.value.openSubtitles,s=metadata.value.subdl
 if(a)return rows([['资源 ID',props.resource.candidate.resource],['原始名称',a.nativeName],['标题',a.title],['字幕格式',a.format],['字幕组',a.releaseSite],['上传时间',a.uploaded],['修订号',a.revision],['评分',a.score],['机器翻译评价',a.machineVote],['语言描述',a.language],['语言标记',a.languages?.join('、')??''],['原包名称',a.packageName],['原包大小',a.packageSize===null?null:bytes(a.packageSize)],['浏览次数',a.views],['下载次数',a.downloads],['上传者',a.uploader],['制作者',a.producer],['校订者',a.verifier],['字幕来源',a.source]])
 if(o)return rows([['资源 ID',props.resource.candidate.resource],['字幕 ID',o.subtitleId],['旧字幕 ID',o.legacyId],['语言',o.language],['上传时间',o.uploaded],['上传者',o.uploader],['上传者 ID',o.uploaderId],['上传者等级',o.uploaderRank],['下载次数',o.downloads],['近期下载次数',o.newDownloads],['评分',o.rating],['票数',o.votes],['FPS',o.fps],['高清',o.hd],['听障字幕',o.hearingImpaired],['仅强制片段',o.foreignPartsOnly],['可信来源',o.trusted],['AI 翻译',o.aiTranslated],['机器翻译',o.machineTranslated]])
 if(s)return rows([['资源 ID',props.resource.candidate.resource],['原始文件名',s.name],['作者',s.author],['语言',s.language],['整季包',s.fullSeason],['听障字幕',s.hearingImpaired],['强制字幕',s.forced],['AI 翻译',s.aiTranslated]])
 return rows([['资源 ID',props.resource.candidate.resource]])
})
const feature=computed(()=>{const o=metadata.value.openSubtitles,s=metadata.value.subdl;if(o){const f=o.feature;return rows([['作品',f.title],['视频标题',f.movieName],['类型',f.type],['年份',f.year],['作品 ID',f.id],['TMDB ID',f.tmdbId],['IMDb ID',f.imdbId],['季',f.season],['集',f.episode],['剧集名称',f.parentTitle],['剧集 ID',f.parentId],['剧集 TMDB ID',f.parentTmdbId],['剧集 IMDb ID',f.parentImdbId]])}return s?rows([['季',s.season],['集',s.episode],['起始集',s.episodeFrom],['结束集',s.episodeEnd]]):[]})
const releases=computed(()=>metadata.value.subdl?.releases??[metadata.value.assrt?.videoName??metadata.value.openSubtitles?.release??props.resource.candidate.release].filter(Boolean))
const sourceFiles=computed(()=>metadata.value.assrt?.files??metadata.value.openSubtitles?.files??[])
const filteredFiles=computed(()=>sourceFiles.value.filter(file=>file.name.toLocaleLowerCase().includes(filter.value.toLocaleLowerCase())))
</script>
<template>
 <section class="metadata-section"><header><h4>来源信息</h4><Button v-if="resource.candidate.provider==='assrt'&&!metadata.assrt?.detailed" size="sm" :disabled="busy||resource.detailState==='loading'" @click="$emit('fetch')">{{ resource.detailState==='loading'?'获取中…':['failed','interrupted'].includes(resource.detailState)?'重试获取详情':'获取来源详情' }}</Button></header><dl><template v-for="row in information" :key="row.label"><dt>{{ row.label }}</dt><dd>{{ row.value }}</dd></template></dl></section>
 <section v-if="releases.length" class="metadata-section"><h4>发布版本</h4><SubtitleRelease v-for="(release,index) in releases" :key="index" :text="release" /></section>
 <section v-if="feature.length" class="metadata-section"><h4>作品与季集</h4><dl><template v-for="row in feature" :key="row.label"><dt>{{ row.label }}</dt><dd>{{ row.value }}</dd></template></dl></section>
 <section v-if="metadata.openSubtitles?.comments" class="metadata-section"><h4>备注</h4><SubtitleRelease :text="metadata.openSubtitles.comments" /></section>
 <section v-if="metadata.openSubtitles?.links?.length" class="metadata-section"><h4>相关链接</h4><a v-for="(link,index) in metadata.openSubtitles.links" :key="index" :href="link.url" target="_blank" rel="noreferrer">{{ link.label||link.url }}</a></section>
 <section v-if="sourceFiles.length" class="metadata-section"><header><h4>来源文件清单</h4><small>{{ sourceFiles.length }} 个文件</small></header><input v-model="filter" type="search" placeholder="筛选来源文件" aria-label="筛选来源文件" /><article v-for="(file,index) in filteredFiles" :key="index"><EliText :text="file.name" ellipsis="start" /><small v-if="file.size!==null||file.id!==null"><template v-if="file.size!==null">{{ metadata.assrt?'约 ':'' }}{{ bytes(file.size) }}</template><template v-if="file.id!==null">{{ file.size!==null?' · ':'' }}文件 ID {{ file.id }}</template></small></article><p v-if="!filteredFiles.length">没有符合条件的文件</p></section>
</template>
<style scoped>
.metadata-section{padding-top:24px;margin-top:24px;border-top:1px solid var(--line);min-width:0}.metadata-section header{display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:16px}.metadata-section h4{margin:0 0 16px;font-size:13px;line-height:1.7}.metadata-section header h4{margin:0}.metadata-section dl{display:grid;grid-template-columns:108px minmax(0,1fr);gap:14px 18px;margin:0;font-size:12px;line-height:1.9}.metadata-section dt,.metadata-section small,.metadata-section p{color:var(--muted)}.metadata-section dd{margin:0;min-width:0;overflow-wrap:anywhere;white-space:pre-wrap}.metadata-section small{font-size:11px}.metadata-section input{width:100%;height:38px;min-width:0;font-size:12px;margin-bottom:6px}.metadata-section article{display:grid;gap:8px;padding:16px 0;border-bottom:1px solid var(--line);min-width:0}.metadata-section .eli-text{display:block;width:100%;font-size:12px}.metadata-section>.subtitle-release+.subtitle-release{margin-top:12px}.metadata-section>a{display:block;margin-top:12px;font-size:12px;line-height:1.8;overflow-wrap:anywhere}.metadata-section p{font-size:12px;line-height:1.8}@media(max-width:480px){.metadata-section dl{grid-template-columns:88px minmax(0,1fr);gap:12px}.metadata-section header{align-items:start;flex-wrap:wrap;gap:10px}}
</style>
