/*
 * main.ts —— 应用入口。
 *
 * 组件在各自 Vue 文件中按需引入；全局令牌来自 styles/tokens.css，
 * 暗色模式由 useTheme 写 html[theme-mode]。
 */
import { createApp } from 'vue'
import { createPinia } from 'pinia'

// TDesign 全局主题变量（:root 的 --td-*）：按需引入组件 CSS 不会自动带入。
// 缺失时 Tabs 的 .t-tabs__nav-wrap 靠 font-size:0 + --td-font-body-medium
// 恢复标签字号，变量为空会把标签宽高压成 0（实测 0×0，只剩首个 tab 内容可见）。
import 'tdesign-vue-next/es/style/index.css'

// 只加载实际使用的组件样式，避免整包 CSS 进入产物。
import 'tdesign-vue-next/es/button/style/index.css'
import 'tdesign-vue-next/es/dialog/style/index.css'
import 'tdesign-vue-next/es/input/style/index.css'
import 'tdesign-vue-next/es/select/style/index.css'
import 'tdesign-vue-next/es/tabs/style/index.css'
import 'tdesign-vue-next/es/textarea/style/index.css'
import 'tdesign-vue-next/es/input-number/style/index.css'
import 'tdesign-vue-next/es/switch/style/index.css'

import '@/styles/app.css'
import App from './App.vue'

const app = createApp(App)
app.use(createPinia())
app.mount('#app')
