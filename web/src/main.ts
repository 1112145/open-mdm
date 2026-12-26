import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './App.vue'
import GoldenDetail from './GoldenDetail.vue'
import GoldenList from './GoldenList.vue'
import ReviewQueue from './ReviewQueue.vue'
import './style.css'

const router = createRouter({
  // Hash URLs need no server-side fallback route.
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/customer' },
    { path: '/golden/:id', component: GoldenDetail, props: true },
    { path: '/:domain', component: GoldenList, props: true },
    { path: '/:domain/reviews', component: ReviewQueue, props: true },
  ],
})

createApp(App).use(router).mount('#app')
