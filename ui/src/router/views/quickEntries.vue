<script>
import Layout from '@layouts/main.vue'
import AttachmentImage from '@components/attachmentImage.vue'
import { parseAndFormatDateTime } from '@utils/format-date'
import store from '@state/store'
import { chunk, filter } from 'lodash'
import { mapState, mapGetters } from 'vuex'
// import axios from 'axios'

export default {
  page: {
    title: 'Quick Entries',
  },
  components: { Layout, AttachmentImage },
  props: {
    user: {
      type: Object,
      required: true,
    },
  },
  data: function() {
    return {
      showUnprocessedOnly: false,
    }
  },
  computed: {
    chunkedQuickEntries() {
      var source = this.showUnprocessedOnly ? filter(this.quickEntries, (x) => x.processDate === null) : this.quickEntries
      return chunk(source, 3)
    },
    ...mapState('vehicles', ['vehicles', 'quickEntries']),
    ...mapGetters('vehicles', ['unprocessedQuickEntries']),
  },
  created() {
    store.dispatch('vehicles/fetchQuickEntries', { force: true }).then((data) => {})
  },
  methods: {
    parseAndFormatDateTime(date) {
      return parseAndFormatDateTime(date)
    },
    markProcessed(entry) {
      store.dispatch('vehicles/setQuickEntryAsProcessed', { id: entry.id }).then((data) => {})
    },
    deleteQuickEntry(entry) {
      var sure = confirm(this.$t('deletequickentry'))
      if (sure) {
        store.dispatch('vehicles/deleteQuickEntry', { id: entry.id }).then((data) => {})
      }
    },
    imageModal(attachmentId) {
      const h = this.$createElement
      const vnode = h('p', { class: 'image' }, [h(AttachmentImage, {
        props: { attachmentId, alt: this.$t('entry.receipt') },
      })])
      this.$buefy.modal.open({
        content: [vnode],
      })
    },
  },
}
</script>

<template>
  <Layout>
    <h1 class="title">{{ $tc('quickentry', 2) }}</h1>
    <b-field>
      <b-switch v-if="unprocessedQuickEntries.length" v-model="showUnprocessedOnly">{{ $t('showunprocessed') }}</b-switch>
    </b-field>
    <div v-for="(chunk, index) in chunkedQuickEntries" :key="index" class="tile is-ancestor">
      <div v-for="entry in chunk" :key="entry.id" class="tile is-parent" :class="{ 'is-4': quickEntries.length <= 3 }">
        <div class="tile is-child">
          <div class="card">
            <div class="card-header">
              <div class="card-header-title">
                {{ parseAndFormatDateTime(entry.createdAt) }}
              </div>
              <b-tag v-if="entry.processDate === null" class="is-align-content-center" type="is-primary">{{ $t('unprocessed') }}</b-tag>
            </div>
            <div class="card-image">
              <AttachmentImage
                class="is-clickable"
                :attachment-id="entry.attachmentId"
                :alt="$t('entry.receipt')"
                @click.native="imageModal(entry.attachmentId)"
              />
            </div>
            <div class="card-content is-flex"
              ><p>{{ entry.comments }}</p></div
            >
            <footer class="card-footer receipt-actions">
              <router-link v-if="entry.processDate === null && vehicles.length" :to="{ path: '/vehicles/' + vehicles[0].id + '/fillup', query: { quickEntryId: entry.id } }" class="card-footer-item"
                >{{ $t('addfillup') }}</router-link
              >
              <router-link v-if="entry.processDate === null && vehicles.length" :to="{ path: '/vehicles/' + vehicles[0].id + '/expense', query: { quickEntryId: entry.id } }" class="card-footer-item"
                >{{ $t('addexpense') }}</router-link
              >

              <button v-if="entry.processDate === null" type="button" class="card-footer-item" @click="markProcessed(entry)">{{ $t('processed') }}</button>
              <p v-else class="card-footer-item">{{ $t('processedon') }} {{ parseAndFormatDateTime(entry.processDate) }}</p>
              <button class="card-footer-item" type="button" @click="deleteQuickEntry(entry)">{{ $t('delete') }}</button>
            </footer>
          </div>
        </div>
      </div>
    </div>
    <div v-if="!quickEntries.length" class="box">
      <p>{{ $tc('quickentry',0) }}</p>
    </div>
  </Layout>
</template>

<style module>
.card-equal-height {
  display: flex;
  flex-direction: column;
  height: 100%;
}
.card-equal-height .card-footer {
  margin-top: auto;
}
</style>

<style scoped>
.receipt-actions button {
  font: inherit;
  color: #485fc7;
  background: transparent;
  border: 0;
  border-right: 1px solid #ededed;
  cursor: pointer;
}
</style>
