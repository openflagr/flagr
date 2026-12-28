<template>
  <p
    v-if="!groups.length"
    class="no-changes"
  >
    No settings changed. Deleting, restoring, or saving a flag without edits looks like this.
  </p>
  <ul
    v-else
    class="change-groups"
  >
    <li
      v-for="(group, i) in groups"
      :key="i"
    >
      <span class="change-group-title">{{ group.title }}</span>
      <span
        v-if="group.status === 'added' || group.status === 'removed'"
        class="change-note"
      >{{ group.status }}</span>
      <ul
        v-if="group.changes.length"
        class="change-fields"
      >
        <li
          v-for="(change, j) in group.changes"
          :key="j"
        >
          <span class="change-label">{{ change.label }}:</span>
          <!-- A new item has no earlier value, so its settings are listed plainly. -->
          <span
            v-if="group.status !== 'changed'"
            class="change-value"
          >{{ change.after }}</span>
          <template v-else>
            <del
              v-if="change.before !== undefined"
              class="change-value"
            >{{ change.before }}</del>
            <span v-if="change.before !== undefined && change.after !== undefined">→</span>
            <ins
              v-if="change.after !== undefined"
              class="change-value"
            >{{ change.after }}</ins>
            <span
              v-if="change.before === undefined"
              class="change-note"
            >added</span>
            <span
              v-else-if="change.after === undefined"
              class="change-note"
            >removed</span>
          </template>
        </li>
      </ul>
    </li>
  </ul>
</template>

<script lang="ts">
import type { FlagChangeGroup } from '@/helpers/flagChanges'

export default {
  name: 'FlagChangeSummary',
  props: {
    groups: {
      type: Array as () => FlagChangeGroup[],
      required: true,
    },
  },
}
</script>

<style lang="scss" scoped>
.no-changes {
  margin: 0;
  font-size: var(--font-size-body);
  color: var(--el-text-color-secondary);
}
.change-groups,
.change-fields {
  margin: 0;
  padding: 0;
  list-style: none;
}
.change-groups {
  display: flex;
  flex-direction: column;
  gap: var(--space-2xs);
  font-size: var(--font-size-body);
}
.change-group-title {
  font-weight: var(--font-weight-semibold);
  overflow-wrap: anywhere;
}
.change-fields {
  padding-left: var(--space-sm);
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--space-3xs) var(--space-2xs);
    margin-top: var(--space-3xs);
  }
}
.change-label,
.change-note {
  color: var(--el-text-color-secondary);
}
.change-group-title + .change-note {
  margin-left: var(--space-2xs);
}
.change-value {
  min-width: 0;
  padding: 0 var(--space-3xs);
  border-radius: var(--space-3xs);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  text-decoration: none;
}
del.change-value {
  background-color: var(--diff-del-bg);
}
ins.change-value {
  background-color: var(--diff-ins-bg);
}
</style>
