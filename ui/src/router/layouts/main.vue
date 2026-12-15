<script>
import NavBar from '@components/nav-bar.vue'

export default {
  components: { NavBar },
}
</script>

<template
  ><div>
    <NavBar />
    <main class="section container hammond-page"> <slot /> </main
  ></div>
</template>

<style>
.hammond-page .column,
.hammond-page .control,
.hammond-page .field,
.hammond-page .entry-context,
.hammond-page .card,
.hammond-page .tile,
.hammond-page fieldset {
  min-width: 0;
}
.hammond-page .title,
.hammond-page .subtitle,
.hammond-page .card-header-title {
  overflow-wrap: anywhere;
}
.hammond-page .entry-addons .control.is-expanded {
  flex: 1 1 0;
  min-width: 0;
}
.hammond-page .entry-addons .select {
  max-width: 100%;
}
.hammond-page .entry-addons .select select {
  max-width: 100%;
  text-overflow: ellipsis;
}
.hammond-page .entry-addons input {
  min-width: 0;
}
.hammond-page input[inputmode="numeric"]::-webkit-inner-spin-button,
.hammond-page input[inputmode="numeric"]::-webkit-outer-spin-button {
  -webkit-appearance: none;
  margin: 0;
}
.hammond-page input[inputmode="numeric"] {
  appearance: textfield;
  -moz-appearance: textfield;
}
.transaction-form {
  max-width: 48rem;
}
.entry-context {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.75rem;
  padding: 1rem;
  margin: 1rem 0;
  border: 1px solid #dbdbdb;
  border-radius: 6px;
}
.entry-context-title {
  grid-column: 1 / -1;
  font-weight: 600;
}
.entry-context .field {
  margin-bottom: 0;
}
.entry-context .datepicker,
.entry-context .datepicker .dropdown,
.entry-context .datepicker .dropdown-trigger,
.entry-context input[type="time"] {
  width: 100%;
}
.entry-form-actions {
  display: flex;
  gap: 0.75rem;
}
.entry-form-actions > * {
  flex: 1 1 0;
}
@media screen and (max-width: 768px) {
  .hammond-page.section {
    padding: 0.875rem 0.875rem 1.5rem;
  }
  .hammond-page .box {
    padding: 0.875rem;
  }
  .hammond-page .title {
    font-size: 1.5rem;
  }
  .hammond-page .subtitle {
    font-size: 1rem;
  }
  .hammond-page .input,
  .hammond-page .textarea,
  .hammond-page .select select {
    font-size: 16px;
    min-height: 44px;
    max-width: 100%;
  }
  .hammond-page .select:not(.is-multiple) {
    height: auto;
  }
  .hammond-page .button,
  .hammond-page .card-footer-item {
    min-height: 44px;
    white-space: normal;
    height: auto;
    text-align: center;
    overflow-wrap: anywhere;
  }
  .hammond-page .button .icon {
    flex-shrink: 0;
  }
  .hammond-page .buttons {
    flex-wrap: wrap;
    gap: 0.375rem;
  }
  .hammond-page .buttons .button {
    margin: 0;
  }
  .hammond-page .checkbox,
  .hammond-page .switch {
    min-height: 44px;
    align-items: center;
  }
  .hammond-page .b-checkbox.checkbox,
  .hammond-page .switch {
    display: inline-flex;
  }
  .hammond-page .card-footer {
    flex-wrap: wrap;
  }
  .hammond-page .card-footer-item {
    flex: 1 1 30%;
    padding: 0.5rem 0.25rem;
  }
  .hammond-page .table-wrapper,
  .hammond-page .bulk-preview-table {
    max-width: 100%;
    overflow-x: auto;
  }
  .hammond-page .b-table .table td {
    overflow-wrap: anywhere;
  }
  .hammond-page .entry-addons .control:not(.is-expanded) .select select {
    max-width: 9rem;
  }
  .entry-context {
    padding: 0.75rem;
    grid-template-columns: minmax(0, 1fr);
  }
  .entry-form-actions {
    flex-direction: column;
  }
  .vehicle-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.5rem;
  }
  .vehicle-actions .button {
    width: 100%;
  }
  .mobile-summary.level {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.75rem;
  }
  .mobile-summary.level .level-item {
    min-width: 0;
    margin: 0;
  }
  .mobile-summary .title {
    font-size: 1.125rem;
  }
  .home-vehicles .card-footer .primary-entry {
    font-weight: 600;
  }
  .hammond-page .quick-entry-reference .select select {
    min-width: 0;
    width: 100%;
    text-overflow: ellipsis;
  }
  .hammond-page .bulk-preview-table input[type="checkbox"],
  .hammond-page #bulk-confirm {
    width: 1.25rem;
    height: 1.25rem;
  }
}
</style>
