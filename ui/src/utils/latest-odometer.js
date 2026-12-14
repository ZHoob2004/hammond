import { validDistanceUnit, vehicleDistanceUnit } from './distance-unit'

const KM_PER_MILE = 1.609344

export function latestOdometer(vehicle, targetUnit) {
  if (!vehicle || (targetUnit !== 0 && targetUnit !== 1)) return ''
  const rows = [...(vehicle.fillups || []), ...(vehicle.expenses || [])]
    .filter(row => row.odoReading > 0 && Number.isFinite(row.odoReading) &&
      (row.distanceUnit === 0 || row.distanceUnit === 1) &&
      Number.isFinite(Date.parse(row.date)) && !row.deletedAt)
    .map(row => ({
      date: Date.parse(row.date),
      reading: row.distanceUnit === targetUnit ? row.odoReading :
        (targetUnit === 1 ? row.odoReading * KM_PER_MILE : row.odoReading / KM_PER_MILE),
    }))
    .sort((a, b) => b.date - a.date || b.reading - a.reading)
  return rows.length ? Math.round(rows[0].reading) : ''
}

// Refresh from the authoritative history after switching vehicles or saving.
// A response must never overwrite user input or a newly selected vehicle.
export async function refreshLatestOdometer(vm, modelKey, fetchVehicle) {
  const model = vm[modelKey]
  const reading = model.odoReading
  const id = vm.selectedVehicle.id
  const unit = validDistanceUnit(model.distanceUnit) ? model.distanceUnit : vehicleDistanceUnit(vm.selectedVehicle, vm.me)
  try {
    const vehicle = await fetchVehicle(id)
    if (vm.selectedVehicle.id === id && vm[modelKey] === model &&
        model.odoReading === reading && (validDistanceUnit(model.distanceUnit) ? model.distanceUnit : vehicleDistanceUnit(vm.selectedVehicle, vm.me)) === unit) {
      model.odoReading = latestOdometer(vehicle, unit)
      vm.odometerSuggestion = model.odoReading
    }
  } catch (err) {
    // The existing local suggestion is still useful if the refresh fails.
    console.log(err)
  }
}


// Changing the selector specifies the units of the entered number. Only
// automatic suggestions are converted/refreshed; manual or historical
// readings are never silently rewritten.
export function changeEntryDistanceUnit(vm, modelKey, unit, editing) {
  if (!validDistanceUnit(unit)) return
  const model = vm[modelKey]
  if (model.distanceUnit === unit) return
  const suggested = !editing && (model.odoReading === '' || model.odoReading === vm.odometerSuggestion)
  model.distanceUnit = unit
  if (suggested) {
    model.odoReading = latestOdometer(vm.selectedVehicle, unit)
    vm.odometerSuggestion = model.odoReading
    return vm.refreshOdometerDefault()
  }
}
