"""Exercise the production container against fresh, synthetic data."""
import json
import sys
import time
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
EMAIL = "smoke@example.test"
PASSWORD = "smoke-test-only-password"

def request(path, method="GET", body=None, token=None, expected=200):
    headers = {}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = token
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        response = urllib.request.urlopen(req, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        result = response.read()
        if response.status != expected:
            raise RuntimeError(f"{method} {path}: expected {expected}, got {response.status}: {result!r}")
        if "application/json" in response.headers.get("Content-Type", ""):
            return json.loads(result)
        return result

for _ in range(60):
    try:
        status = request("/api/system/status")
        break
    except (OSError, RuntimeError, ValueError):
        time.sleep(1)
else:
    raise RuntimeError("Container did not become ready")

assert b"<html" in request("/").lower()
assert status["initialized"] is False
request("/api/me", expected=401)
request("/api/auth/initialize", "POST", {
    "name": "Smoke test user", "email": EMAIL, "password": PASSWORD,
    "currency": "USD", "distanceUnit": 0,
}, expected=201)
assert request("/api/system/status")["initialized"] is True
login = request("/api/login", "POST", {"email": EMAIL, "password": PASSWORD})
token = login["token"]
me = request("/api/me", token=token)
assert me["email"] == EMAIL
vehicle = request("/api/vehicles", "POST", {
    "nickname": "CI sedan", "registration": "CI-001", "make": "Example",
    "model": "Sedan", "yearOfManufacture": 2015, "fuelUnit": 2, "fuelType": 0,
}, token, 201)
vp = "/api/vehicles/" + vehicle["id"]
for date, reading in [("2024-01-15T08:00:00Z", 10000), ("2024-01-15T17:00:00Z", 10300)]:
    request(vp + "/fillups", "POST", {
        "vehicleId": vehicle["id"], "userId": me["id"], "date": date,
        "odoReading": reading, "fuelUnit": 2, "fuelQuantity": 10,
        "perUnitPrice": 3.5, "totalAmount": 35, "isTankFull": True,
        "hasMissedFillup": False,
    }, token, 201)
request(vp + "/expenses", "POST", {
    "vehicleId": vehicle["id"], "userId": me["id"], "date": "2024-01-16T08:00:00Z",
    "odoReading": 10320, "amount": 45, "expenseType": "Maintenance",
}, token, 201)
fillups = request(vp + "/fillups", token=token)
assert len(fillups) == 2 and fillups[0]["odoReading"] == 10300
report = request(vp + "/mileage?since=2024-01-01T00%3A00%3A00Z&mileageOption=mpg", token=token)
assert len(report) == 1 and abs(report[0]["mileage"] - 30) < 1e-4, report
assert request(vp + "/expenses", token=token)[0]["amount"] == 45
assert request(vp + "/stats", token=token)[0]["expenditureTotal"] == 115
request("/api/refresh", "POST", {"refreshToken": login["refreshToken"]}, token)
print("Production image smoke test passed")
