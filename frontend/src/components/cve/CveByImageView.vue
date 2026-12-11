<script setup lang="ts">
import { computed, ref } from 'vue'
import { useOverviewData } from '../../composables/useOverviewData'
import { projectAccent } from '../../lib/overview'
import type { WindowKey } from '../../types/overview'
import { useProducts } from '../../composables/useProducts'
import { isPRProject, projectInProduct } from '../../lib/project'
import CveExposureTable from '../CveExposureTable.vue'

const { projects: allProjects } = useOverviewData(ref<WindowKey>('24h'))
const { products, selected } = useProducts()

// The snapshot is cross-product; this view shows the selected product only.
const projects = computed(() => {
  const ids = products.value.map(p => p.id)
  return allProjects.value.filter(p =>
    isPRProject(p.project)
      ? projectInProduct(p.project, selected.value.id, ids)
      : p.project.split(':')[0] === selected.value.id)
})

// Same name-sorted accent assignment Overview used.
const accentOrder = computed(() => projects.value.map(p => p.project).sort())
function accentOf(project: string): string {
  return projectAccent(accentOrder.value, project)
}
</script>

<template>
  <CveExposureTable :projects="projects" :accent-of="accentOf" />
</template>
