import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'Home',
      component: () => import('@/views/home/index.vue'),
      meta: { title: 'Home' }
    },
    {
      path: '/devices',
      name: 'Devices',
      component: () => import('@/views/devices/index.vue'),
      meta: { title: 'Devices' }
    },
    {
      path: '/tasks',
      name: 'Tasks',
      component: () => import('@/views/tasks/index.vue'),
      meta: { title: 'Tasks' }
    },
    {
      path: '/tasks/:id',
      name: 'TaskDetail',
      component: () => import('@/views/tasks/detail.vue'),
      meta: { title: 'Task Detail' }
    },
    {
      path: '/cases',
      name: 'Cases',
      component: () => import('@/views/cases/index.vue'),
      meta: { title: 'Test Cases' }
    },
    {
      path: '/reports',
      name: 'Reports',
      component: () => import('@/views/reports/index.vue'),
      meta: { title: 'Test Reports' }
    },
    {
      path: '/suites',
      name: 'Suites',
      component: () => import('@/views/suites/index.vue'),
      meta: { title: 'Test Suites' }
    },
    {
      path: '/reports/:id',
      name: 'ReportDetail',
      component: () => import('@/views/reports/detail.vue'),
      meta: { title: 'Report Detail' }
    },
    {
      path: '/settings',
      name: 'Settings',
      component: () => import('@/views/settings/index.vue'),
      meta: { title: 'Settings' }
    },
    {
      path: '/models',
      name: 'Models',
      component: () => import('@/views/models/index.vue'),
      meta: { title: 'Models' }
    },
    {
      path: '/models/new',
      name: 'NewModel',
      component: () => import('@/views/models/edit.vue'),
      meta: { title: 'New Model' }
    },
    {
      path: '/models/:id/edit',
      name: 'EditModel',
      component: () => import('@/views/models/edit.vue'),
      meta: { title: 'Edit Model' }
    }
  ]
})

export default router
