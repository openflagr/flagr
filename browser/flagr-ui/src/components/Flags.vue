<template>
  <div class="container">
    <spinner v-if="!loaded" />

    <div v-if="loaded">
      <!-- Toolbar: Search + Create Flag button -->
      <div class="flags-toolbar">
        <div class="flags-search-wrap">
          <el-icon class="flags-search-icon">
            <Search />
          </el-icon>
          <el-input
            v-model="searchTerm"
            v-focus
            placeholder="Search flags by ID, key, description, or tags..."
            size="large"
            data-testid="search-input"
            class="flags-search"
            clearable
          />
        </div>
        <el-button
          v-if="!evalOnlyMode"
          type="primary"
          size="large"
          data-testid="create-flag-btn"
          @click="showCreateModal = true"
        >
          <el-icon><Plus /></el-icon>
          Create Flag
        </el-button>
      </div>

      <!-- Empty: no flags, or search miss -->
      <div
        v-if="filteredFlags.length === 0"
        class="card--cue flags-empty"
        data-testid="flags-empty"
      >
        <p class="card--cue-title">
          {{ emptyStateTitle }}
        </p>
        <p class="card--cue-body">
          {{ emptyStateBody }}
        </p>
        <div class="flags-empty-actions">
          <el-button
            v-if="loadFailed"
            size="small"
            data-testid="retry-flags-btn"
            @click="flagsListPage.refreshFlags(page)"
          >
            Retry
          </el-button>
          <el-button
            v-else-if="hasActiveSearch"
            size="small"
            @click="clearSearch"
          >
            Clear search
          </el-button>
          <el-button
            v-else-if="!evalOnlyMode"
            type="primary"
            size="small"
            data-testid="create-flag-empty-btn"
            @click="showCreateModal = true"
          >
            <el-icon><Plus /></el-icon>
            Create Flag
          </el-button>
        </div>
      </div>

      <!-- Flags Table -->
      <el-card
        v-else
        shadow="never"
        class="flags-table-card"
      >
        <el-table
          :data="filteredFlags"
          :highlight-current-row="false"
          :default-sort="{ prop: 'id', order: 'descending' }"
          virtual-scroll
          size="small"
          max-height="calc(100dvh - 240px)"
          style="width: 100%"
          data-testid="flags-table"
          @row-click="goToRow"
        >
          <el-table-column
            prop="id"
            align="center"
            label="Flag ID"
            sortable
            width="100"
          />
          <el-table-column
            prop="description"
            label="Description"
            min-width="250"
          >
            <template #default="scope">
              <div class="flag-desc-cell">
                <span class="flag-desc-text">{{ scope.row.description }}</span>
                <span
                  v-if="scope.row.key"
                  class="flag-key-tag"
                >key: {{ scope.row.key }}</span>
              </div>
            </template>
          </el-table-column>
          <el-table-column
            prop="tags"
            label="Tags"
            min-width="160"
          >
            <template #default="scope">
              <div class="flag-tags-cell">
                <el-tag
                  v-for="tag in scope.row.tags"
                  :key="tag.id"
                  size="small"
                  effect="plain"
                  disable-transitions
                  :style="{ backgroundColor: tagColor(tag.value), borderColor: 'transparent' }"
                >
                  {{ tag.value }}
                </el-tag>
                <span
                  v-if="!scope.row.tags.length"
                  class="flags-empty-tag"
                >—</span>
              </div>
            </template>
          </el-table-column>
          <el-table-column
            prop="updatedBy"
            label="Updated By"
            sortable
            width="140"
          />
          <el-table-column
            prop="updatedAt"
            label="Updated At"
            :formatter="datetimeFormatter"
            sortable
            width="130"
          />
          <el-table-column
            prop="enabled"
            label="Status"
            sortable
            align="center"
            width="120"
            :filters="[{ text: 'Enabled', value: true }, { text: 'Disabled', value: false }]"
            :filter-method="filterStatus"
          >
            <template #default="scope">
              <el-tag
                :type="scope.row.enabled ? 'primary' : 'info'"
                effect="light"
                size="small"
                round
                disable-transitions
              >
                {{ scope.row.enabled ? "Enabled" : "Disabled" }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </el-card>

      <!-- Deleted Flags (not applicable in read-only mode: no soft-deletes in a JSON source) -->
      <el-card
        v-if="!evalOnlyMode"
        shadow="never"
        class="flags-table-card"
      >
        <template #header>
          <div class="el-card-header">
            <div class="flex-row">
              <div class="flex-row-left">
                <h2>Deleted Flags</h2>
              </div>
              <div class="flex-row-right" />
            </div>
          </div>
        </template>
        <el-collapse
          class="deleted-flags-inner"
          data-testid="deleted-flags-section"
          @change="flagsListPage.fetchDeletedFlags(page)"
        >
          <el-collapse-item title="View deleted flags">
            <div
              v-if="!deletedFlagsLoaded"
              class="card--empty"
            >
              Loading...
            </div>
            <div v-else-if="deletedFlags.length">
              <div class="flags-search-wrap deleted-flags-search">
                <el-icon class="flags-search-icon">
                  <Search />
                </el-icon>
                <el-input
                  v-model="deletedSearchTerm"
                  placeholder="Search deleted flags by ID, key, description, or tags..."
                  aria-label="Search deleted flags"
                  data-testid="deleted-search-input"
                  class="flags-search"
                  clearable
                />
              </div>
              <el-table
                :data="filteredDeletedFlags"
                empty-text="No matching deleted flags"
                data-testid="deleted-flags-table"
                :highlight-current-row="false"
                :default-sort="{ prop: 'id', order: 'descending' }"
                virtual-scroll
                size="small"
                max-height="calc(100dvh - 240px)"
                style="width: 100%"
              >
                <el-table-column
                  prop="id"
                  align="center"
                  label="Flag ID"
                  sortable
                  width="120"
                />
                <el-table-column
                  prop="description"
                  label="Description"
                  min-width="300"
                >
                  <template #default="scope">
                    <div class="flag-desc-cell">
                      <span class="flag-desc-text">{{ scope.row.description }}</span>
                      <span
                        v-if="scope.row.key"
                        class="flag-key-tag"
                      >key: {{ scope.row.key }}</span>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column
                  prop="tags"
                  label="Tags"
                  min-width="200"
                >
                  <template #default="scope">
                    <el-tag
                      v-for="tag in scope.row.tags"
                      :key="tag.id"
                      size="small"
                      effect="plain"
                      disable-transitions
                      :style="{ backgroundColor: tagColor(tag.value), borderColor: 'transparent' }"
                    >
                      {{ tag.value }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column
                  prop="updatedBy"
                  label="Updated By"
                  sortable
                  width="160"
                />
                <el-table-column
                  prop="updatedAt"
                  label="Updated At"
                  :formatter="datetimeFormatter"
                  sortable
                  width="160"
                />
                <el-table-column
                  prop="action"
                  label="Action"
                  align="center"
                  width="200"
                >
                  <template #default="scope">
                    <el-button
                      size="small"
                      plain
                      :data-testid="'view-history-' + scope.row.id"
                      @click="flagsListPage.openDeletedFlagHistory(page, scope.row)"
                    >
                      View history
                    </el-button>
                    <el-button
                      type="warning"
                      size="small"
                      plain
                      :data-testid="'restore-flag-' + scope.row.id"
                      @click="flagsListPage.restoreFlag(page, scope.row)"
                    >
                      Restore
                    </el-button>
                  </template>
                </el-table-column>
              </el-table>
            </div>
            <div
              v-else
              class="card--empty"
            >
              No deleted flags
            </div>
          </el-collapse-item>
        </el-collapse>
      </el-card>
    </div>
  </div>

  <!-- Deleted Flag History (read-only) -->
  <el-dialog
    v-model="deletedHistoryVisible"
    :title="deletedHistoryTitle"
    width="var(--history-dialog-width)"
    destroy-on-close
  >
    <div
      class="deleted-flag-history"
      data-testid="deleted-flag-history"
    >
      <div
        v-if="!deletedHistoryLoaded"
        class="card--empty"
      >
        Loading...
      </div>
      <flag-history
        v-else-if="deletedHistoryFlag?.id && deletedHistorySnapshots.length"
        :flag-id="deletedHistoryFlag.id"
        :snapshots="deletedHistorySnapshots"
        :show-copy-links="false"
      />
      <div
        v-else
        class="card--empty"
      >
        No history for this flag
      </div>
    </div>
  </el-dialog>

  <!-- Create Flag Modal -->
  <el-dialog
    v-model="showCreateModal"
    title="Create Flag"
    width="500px"
    :close-on-click-modal="false"
    destroy-on-close
  >
    <div class="create-flag-body">
      <label class="create-flag-label">Description</label>
      <el-input
        v-model="newFlag.description"
        placeholder="e.g. Enable new onboarding flow"
        data-testid="new-flag-input"
        size="large"
        @keyup.enter="flagsListPage.createFlag(page)"
      />
      <p class="create-flag-hint">
        A short description of what this feature flag controls.
      </p>

      <div class="create-flag-options">
        <div class="create-flag-option">
          <el-button
            type="primary"
            :disabled="!newFlag.description || createInFlight"
            data-testid="create-flag-submit-btn"
            @click="flagsListPage.createFlag(page)"
          >
            Create Flag
          </el-button>
          <span class="create-flag-option-sub">Blank flag — configure variants and segments yourself</span>
        </div>
        <div class="create-flag-option">
          <el-button
            type="primary"
            plain
            :disabled="!newFlag.description || createInFlight"
            data-testid="create-boolean-flag-btn"
            @click="flagsListPage.createBooleanFlag(page)"
          >
            Create Boolean Flag
          </el-button>
          <span class="create-flag-option-sub">Ready-to-use flag with on/off variants and a 100% rollout</span>
        </div>
      </div>
    </div>
    <template #footer>
      <el-button @click="showCreateModal = false">
        Cancel
      </el-button>
    </template>
  </el-dialog>
</template>


<script lang="ts">
import { Plus, Search } from '@element-plus/icons-vue'
import FlagHistory from '@/components/FlagHistory.vue'
import Spinner from '@/components/Spinner.vue'
import { getFlagsCache } from '@/pages/flagsListPage'
import helpers from '@/helpers/helpers'
import { tagColor } from '@/helpers/tagColor'
import { castFlagsList } from '@/helpers/vuePageCast'
import { evalOnlyMode } from '@/helpers/serverMode'
import * as flagsListPage from '@/pages/flagsListPage'
import {
  datetimeFormatter,
  filterFlags,
  filterStatus,
  mountFlagsList,
} from '@/pages/flagsListPage'
import type { Flag, FlagSnapshot } from '@/api/types'

const { debounce } = helpers

export default {
  name: 'Flags',
  components: {
    spinner: Spinner,
    FlagHistory,
    Plus,
    Search,
  },
  setup() {
    return { evalOnlyMode }
  },
  data() {
    const cached = getFlagsCache()
    return {
      flagsListPage,
      loaded: !!cached,
      loadFailed: false,
      flags: cached ? cached.flags : [] as Flag[],
      deletedFlagsLoaded: false,
      deletedFlags: [] as Flag[],
      deletedHistoryVisible: false,
      deletedHistoryLoaded: false,
      deletedHistoryFlag: null as Flag | null,
      deletedHistorySnapshots: [] as FlagSnapshot[],
      searchTerm: '',
      debouncedSearchTerm: '',
      deletedSearchTerm: '',
      debouncedDeletedSearchTerm: '',
      showCreateModal: false,
      createInFlight: false,
      newFlag: {
        description: '',
      },
      visHandler: null as (() => void) | null,
      debouncedUpdate: null as (() => void) | null,
      debouncedDeletedUpdate: null as (() => void) | null,
    }
  },
  computed: {
    page() {
      return castFlagsList(this)
    },
    filteredFlags(): Flag[] {
      return filterFlags(this.flags, this.debouncedSearchTerm)
    },
    filteredDeletedFlags(): Flag[] {
      return filterFlags(this.deletedFlags, this.debouncedDeletedSearchTerm)
    },
    deletedHistoryTitle(): string {
      return `History of deleted flag ${this.deletedHistoryFlag?.id ?? ''}`
    },
    hasActiveSearch(): boolean {
      return this.debouncedSearchTerm.trim().length > 0
    },
    emptyStateTitle(): string {
      if (this.loadFailed) return 'Couldn’t load flags'
      return this.hasActiveSearch ? 'No matching flags' : 'No flags yet'
    },
    emptyStateBody(): string {
      if (this.loadFailed) {
        return 'The flag list failed to load — the server may be unreachable. Retry, or reload the page.'
      }
      return this.hasActiveSearch
        ? 'Try a different ID, key, description, or tag — or clear the search.'
        : 'Create a flag to start targeting. Use a boolean flag for a ready-made on/off setup.'
    },
  },
  watch: {
    searchTerm() {
      this.debouncedUpdate?.()
    },
    deletedSearchTerm() {
      this.debouncedDeletedUpdate?.()
    },
    // Late /health (past the 1.5s mount bound): the initial fetch went
    // through the CRUD path, which a real eval-only server doesn't register —
    // refetch through the export path once the mode is known.
    evalOnlyMode(readonly: boolean) {
      if (readonly) {
        flagsListPage.refreshFlags(this.page)
      }
    },
  },

  beforeUnmount() {
    if (this.visHandler) document.removeEventListener('visibilitychange', this.visHandler)
  },

  mounted() {
    this.visHandler = () => {
      if (!document.hidden) flagsListPage.refreshFlags(this.page)
    }
    document.addEventListener('visibilitychange', this.visHandler)
  },

  created() {
    this.debouncedUpdate = debounce(() => {
      this.debouncedSearchTerm = this.searchTerm
    }, 150)
    this.debouncedDeletedUpdate = debounce(() => {
      this.debouncedDeletedSearchTerm = this.deletedSearchTerm
    }, 150)
    mountFlagsList(this.page)
  },
  methods: {
    goToRow(row: Flag) {
      flagsListPage.goToFlag(this.page, row)
    },
    clearSearch() {
      this.searchTerm = ''
      this.debouncedSearchTerm = ''
    },
    tagColor,
    datetimeFormatter,
    filterStatus,
  },
}
</script>

<style lang="scss" scoped>
.flags-toolbar {
  display: flex;
  align-items: center;
  gap: var(--space-xs);
  margin-bottom: var(--space-sm);
}
.flags-search-wrap {
  flex: 1;
  position: relative;
  display: flex;
  align-items: center;
}
.flags-search-icon {
  position: absolute;
  left: var(--space-xs);
  top: 50%;
  transform: translateY(-50%);
  z-index: 1;
  font-size: 18px;
  color: var(--el-text-color-placeholder);
  pointer-events: none;
}
.flags-search :deep(.el-input__wrapper) {
  padding-left: 40px;
  border-radius: 24px;
  box-shadow: var(--shadow-sm);
  background-color: var(--el-bg-color);
  transition: box-shadow 0.2s;
}
.flags-search :deep(.el-input__wrapper):hover,
.flags-search :deep(.el-input__wrapper.is-focus) {
  box-shadow: var(--shadow-md);
}
.flags-empty {
  margin-bottom: var(--space-md);
}
.flags-empty-actions {
  margin-top: var(--space-sm);
  display: flex;
  gap: var(--space-2xs);
}
.flags-table-card {
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
  border-radius: var(--radius-xl);
}
.flags-table-card :deep(.el-table) {
  border: none;
}
.flags-table-card :deep(.el-table) th.el-table__cell {
  background-color: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font-weight: 600;
  font-size: 12px;
  letter-spacing: var(--letter-spacing-tight);
}
.flags-table-card :deep(.el-table) .el-table__row {
  cursor: pointer;
}
.flags-table-card :deep(.el-table) .el-table__row:hover {
  background-color: var(--el-color-primary-light-9);
}
.flags-table-card :deep(.el-table) td.el-table__cell {
  border-bottom: 1px solid var(--el-border-color-lighter);
  white-space: nowrap;
  padding: var(--space-2xs) 0;
}
.flags-table-card :deep(.el-table) .el-table__header-wrapper tr:first-child th:first-child {
  border-top-left-radius: 8px;
}
.flags-table-card :deep(.el-table) .el-table__header-wrapper tr:first-child th:last-child {
  border-top-right-radius: 8px;
}
.flags-table-card :deep(.el-table) td.el-table__cell:first-child {
  white-space: nowrap;
}
.flag-desc-cell {
  display: flex;
  flex-direction: column;
}
.flag-desc-text {
  font-weight: 500;
  font-size: 13px;
  color: var(--el-text-color-primary);
}
.flag-key-tag {
  font-size: 11px;
  color: var(--el-text-color-placeholder);
  font-family: var(--font-mono);
  margin-top: 1px;
}
.flag-tags-cell {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3xs);
}
.flags-empty-tag {
  color: var(--el-text-color-placeholder);
  font-size: 13px;
}
.deleted-flags-inner {
  .deleted-flags-search {
    // Room for the input's shadow, which the collapse would clip.
    margin: var(--space-3xs) var(--space-3xs) var(--space-xs);
    width: auto;
  }
  :deep(.el-collapse-item__header) {
    font-size: 12px;
    font-weight: 500;
    color: var(--el-text-color-secondary);
    padding: var(--space-3xs) 0;
  }
  :deep(.el-collapse-item__content) {
    padding-bottom: var(--space-3xs);
  }
}
.deleted-flag-history {
  max-height: var(--history-dialog-max-height);
  overflow-y: auto;
}
.create-flag-body {
  padding: var(--space-2xs) 0;
}
.create-flag-label {
  display: block;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-regular);
  margin-bottom: var(--space-2xs);
}
.create-flag-hint {
  margin: var(--space-2xs) 0 0;
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}
.create-flag-options {
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
  margin-top: var(--space-md);
  padding-top: var(--space-md);
  border-top: 1px solid var(--el-border-color-light);
}
.create-flag-option {
  display: flex;
  flex-direction: column;
  gap: var(--space-3xs);
  align-items: flex-start;
}
.create-flag-option-sub {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
  line-height: 1.4;
}
@media (max-width: 640px) {
  .flags-toolbar {
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-2xs);
  }
  .flags-search-wrap {
    width: 100%;
  }
}
</style>
