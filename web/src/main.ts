import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import AdminPage from './AdminPage.vue'
import AllowPage from './AllowPage.vue'
import App from './App.vue'
import AssistantsPage from './AssistantsPage.vue'
import CodeLists from './CodeLists.vue'
import { lang } from './i18n'
import GoldenDetail from './GoldenDetail.vue'
import GoldenList from './GoldenList.vue'
import ImportPage from './ImportPage.vue'
import JobList from './JobList.vue'
import ModelEditor from './ModelEditor.vue'
import QualityPage from './QualityPage.vue'
import ReviewQueue from './ReviewQueue.vue'
import './style.css'

const router = createRouter({
  // Hash URLs need no server-side fallback route.
  history: createWebHashHistory(),
  routes: [
    { path: '/', component: { render: () => null } },
    { path: '/golden/:id', component: GoldenDetail, props: true },
    { path: '/d/:domain', component: GoldenList, props: true },
    { path: '/d/:domain/reviews', component: ReviewQueue, props: true },
    { path: '/d/:domain/import', component: ImportPage, props: true },
    { path: '/d/:domain/quality', component: QualityPage, props: true },
    { path: '/d/:domain/model', component: ModelEditor, props: true },
    { path: '/new-domain', component: ModelEditor, props: { domain: '' } },
    { path: '/codes', component: CodeLists },
    { path: '/jobs', component: JobList },
    { path: '/assistants', component: AssistantsPage },
    { path: '/allow', component: AllowPage },
    { path: '/admin', component: AdminPage },
    { path: '/docs', redirect: () => `/docs/${lang.value}` },
    { path: '/docs/:language(en|vi)/:page?', component: () => import('./GuidePage.vue'), props: true },
  ],
})

createApp(App).use(router).mount('#app')
