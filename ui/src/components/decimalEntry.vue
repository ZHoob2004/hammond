<script>
import { parseDecimalEntry, decimalEntryText, decimalEntryError } from '@utils/numeric-entry'

export default {
  props: {
    value: { type: [Number, String], default: null },
    positive: Boolean,
  },
  data() {
    return { raw: decimalEntryText(this.value) }
  },
  watch: {
    value(value) {
      // Preserve the user's separator, trailing decimal point and cursor
      // while the parent's numeric model reflects the current input.
      if (value !== parseDecimalEntry(this.raw) || (value == null && this.raw === '')) {
        this.raw = decimalEntryText(value)
      }
      this.$nextTick(this.validate)
    },
    positive() {
      this.$nextTick(this.validate)
    },
  },
  mounted() {
    this.validate()
  },
  methods: {
    validate() {
      const error = decimalEntryError(this.raw, this.positive)
      this.$refs.input.setCustomValidity(error ? this.$t('entry.' + error) : '')
    },
    onInput(event) {
      this.raw = event.target.value
      this.validate()
      this.$emit('input', parseDecimalEntry(this.raw))
    },
  },
}
</script>

<template>
  <input ref="input" class="input" type="text" inputmode="decimal" autocomplete="off"
    :value="raw" @input="onInput" />
</template>
