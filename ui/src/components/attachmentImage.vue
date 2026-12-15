<script>
import axios from 'axios'

export default {
  props: {
    attachmentId: { type: String, required: true },
    alt: { type: String, default: '' },
  },
  data() {
    return { objectUrl: '', requestSerial: 0, failed: false }
  },
  watch: {
    attachmentId: {
      immediate: true,
      handler() {
        this.load()
      },
    },
  },
  beforeDestroy() {
    this.requestSerial++
    this.release()
  },
  methods: {
    release() {
      if (this.objectUrl) URL.revokeObjectURL(this.objectUrl)
      this.objectUrl = ''
    },
    async load() {
      const serial = ++this.requestSerial
      this.release()
      this.failed = false
      try {
        const { data } = await axios.get('/api/attachments/' + encodeURIComponent(this.attachmentId) + '/file', { responseType: 'blob' })
        if (serial !== this.requestSerial) return
        if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(data.type)) {
          this.failed = true
          return
        }
        this.objectUrl = URL.createObjectURL(data)
      } catch (_) {
        if (serial === this.requestSerial) this.failed = true
      }
    },
  },
}
</script>

<template>
  <div class="attachment-image" :data-attachment-id="attachmentId">
    <img v-if="objectUrl" :src="objectUrl" :alt="alt" />
    <p v-else-if="failed" class="has-text-grey p-2">{{ $t('attachment.previewUnavailable') }}</p>
  </div>
</template>
