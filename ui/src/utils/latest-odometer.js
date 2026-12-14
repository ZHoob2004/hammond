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
