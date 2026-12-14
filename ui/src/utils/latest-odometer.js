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
  const unit = vm.me.distanceUnit
  try {
    const vehicle = await fetchVehicle(id)
    if (vm.selectedVehicle.id === id && vm[modelKey] === model &&
        model.odoReading === reading && vm.me.distanceUnit === unit) {
      model.odoReading = latestOdometer(vehicle, unit)
    }
  } catch (err) {
    // The existing local suggestion is still useful if the refresh fails.
    console.log(err)
  }
}
