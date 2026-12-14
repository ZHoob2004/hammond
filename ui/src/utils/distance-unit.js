export function validDistanceUnit(unit) {
  return unit === 0 || unit === 1
}

export function vehicleDistanceUnit(vehicle, user) {
  return validDistanceUnit(vehicle?.distanceUnit) ? vehicle.distanceUnit :
    validDistanceUnit(user?.distanceUnit) ? user.distanceUnit : 0
}

export function distanceUnitKey(unit) {
  return unit === 0 ? 'miles' : unit === 1 ? 'kilometers' : null
}
