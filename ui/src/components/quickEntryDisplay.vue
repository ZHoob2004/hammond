<script>
import { mapGetters } from 'vuex'
import { parseAndFormatDateTime } from '@utils/format-date'
import store from '@state/store'

export default {
  model: {
    prop: 'quickEntry',
    event: 'change',
  },
  props: {
    user: { type: Object, required: true },
    quickEntry: { type: Object, default: null },
    entryId: { type: String, default: '' },
  },
  data() {
    return { preselected: false }
  },
  computed: {
    ...mapGetters('vehicles', ['unprocessedQuickEntries']),
    selectedId() {
      return this.quickEntry ? this.quickEntry.id : ''
    },
  },
  watch: {
    unprocessedQuickEntries: {
      immediate: true,
      handler(entries) {
        if (this.preselected || !this.entryId || this.quickEntry) return
        const entry = entries.find(row => row.id === this.entryId)
        if (entry) {
          this.preselected = true
          this.$emit('change', entry)
        }
      },
    },
  },
  created() {
    if (this.entryId) store.dispatch('vehicles/fetchQuickEntries', { force: true }).catch(() => {})
  },
  methods: {
    parseAndFormatDateTime,
    selectEntry(id) {
      this.preselected = true
      const entry = this.unprocessedQuickEntries.find(row => row.id === id) || null
      this.$emit('change', entry)
    },
    showQuickEntry() {
      if (!this.quickEntry) return
      const h = this.$createElement
      const vnode = h('p', { class: 'image' }, [
        h('img', {
          attrs: {
            src: `/api/attachments/${this.quickEntry.attachmentId}/file?access_token=${this.user.token}`,
            alt: this.$t('entry.receipt'),
          },
        }),
      ])
      this.$buefy.modal.open({ content: [vnode] })
    },
  },
}
</script>

<template>
  <div v-if="unprocessedQuickEntries.length" class="quick-entry-reference">
    <b-field :label="$t('referquickentry')" class="entry-addons">
      <b-select :value="selectedId" :aria-label="$t('referquickentry')" expanded @input="selectEntry">
        <option value="">{{ $t('entry.noreceipt') }}</option>
        <option v-for="option in unprocessedQuickEntries" :key="option.id" :value="option.id">
          {{ $t('created') }}: {{ parseAndFormatDateTime(option.createdAt) }}
        </option>
      </b-select>
      <p v-if="quickEntry" class="control">
        <b-button type="is-primary" @click="showQuickEntry">{{ $t('show') }}</b-button>
      </p>
    </b-field>
  </div>
</template>
