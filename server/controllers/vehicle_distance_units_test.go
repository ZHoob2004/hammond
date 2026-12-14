package controllers_test

import (
	"testing"

	"hammond/db"
	"hammond/internal/testfixture"
)

func TestVehicleAndEntryDistanceUnits(t *testing.T) {
	h:=newAPIHarness(t,true)
	token:=h.login(t,testfixture.AdminEmail,testfixture.Password).Token
	owner:=h.fixture.Admin.ID
	body:=map[string]any{"nickname":"Distance test","registration":"UNIT-1","make":"Example","model":"Car","fuelUnit":2,"fuelType":0}
	vehicle:=decode[db.Vehicle](t,h.request(t,"POST","/vehicles",token,body,201))
	p:="/vehicles/"+vehicle.ID
	getVehicle:=func() db.Vehicle { return decode[db.Vehicle](t,h.request(t,"GET",p,token,nil,200)) }
	if vehicle.DistanceUnit!=nil || getVehicle().DistanceUnit!=nil {t.Fatal("legacy defaults should remain null")}
	fillup:=map[string]any{"vehicleId":vehicle.ID,"userId":owner,"date":"2024-03-01T12:00:00Z","odoReading":1000,"fuelUnit":2,"fuelQuantity":10,"perUnitPrice":3.5,"totalAmount":35,"isTankFull":true}
	expense:=map[string]any{"vehicleId":vehicle.ID,"userId":owner,"date":"2024-03-02T12:00:00Z","odoReading":1800,"amount":20,"expenseType":"Maintenance"}
	addFillup:=func(want db.DistanceUnit) db.Fillup {
		t.Helper()
		f:=decode[db.Fillup](t,h.request(t,"POST",p+"/fillups",token,fillup,201))
		if f.DistanceUnit!=want {t.Fatalf("fillup: got %d want %d",f.DistanceUnit,want)}
		return f
	}
	addExpense:=func(want db.DistanceUnit) db.Expense {
		t.Helper()
		e:=decode[db.Expense](t,h.request(t,"POST",p+"/expenses",token,expense,201))
		if e.DistanceUnit!=want {t.Fatalf("expense: got %d want %d",e.DistanceUnit,want)}
		return e
	}
	old:=addFillup(db.MILES)
	body["distanceUnit"]=1
	h.request(t,"PUT",p,token,body,200)
	if v:=getVehicle(); v.DistanceUnit==nil || *v.DistanceUnit!=db.KILOMETERS {t.Fatalf("vehicle default: %+v",v)}
	delete(body,"distanceUnit")
	h.request(t,"PUT",p,token,body,200)
	if v:=getVehicle(); v.DistanceUnit==nil || *v.DistanceUnit!=db.KILOMETERS {t.Fatal("legacy update cleared default")}
	fillup["date"]="2024-03-03T12:00:00Z"
	fillup["odoReading"]=2000
	km:=addFillup(db.KILOMETERS)
	exp:=addExpense(db.KILOMETERS)
	fillup["distanceUnit"]=0
	expense["distanceUnit"]=0
	addFillup(db.MILES)
	addExpense(db.MILES)
	delete(fillup,"distanceUnit")
	delete(expense,"distanceUnit")
	h.request(t,"POST","/me/settings",token,map[string]any{"currency":"USD","distanceUnit":1,"dateFormat":"MM/dd/yyyy"},200)
	fillup["odoReading"]=1001
	h.request(t,"PUT",p+"/fillups/"+old.ID,token,fillup,200)
	got:=decode[db.Fillup](t,h.request(t,"GET",p+"/fillups/"+old.ID,token,nil,200))
	if got.DistanceUnit!=db.MILES||got.OdoReading!=1001{t.Fatalf("historical units changed: %+v",got)}
	h.request(t,"PUT",p+"/expenses/"+exp.ID,token,expense,200)
	gotExpense:=decode[db.Expense](t,h.request(t,"GET",p+"/expenses/"+exp.ID,token,nil,200))
	if gotExpense.DistanceUnit!=db.KILOMETERS{t.Fatal("legacy edit changed expense units")}
	fillup["distanceUnit"]=0
	expense["distanceUnit"]=0
	h.request(t,"PUT",p+"/fillups/"+km.ID,token,fillup,200)
	h.request(t,"PUT",p+"/expenses/"+exp.ID,token,expense,200)
	if got:=decode[db.Fillup](t,h.request(t,"GET",p+"/fillups/"+km.ID,token,nil,200));got.DistanceUnit!=db.MILES{t.Fatal("zero enum update lost")}
	if got:=decode[db.Expense](t,h.request(t,"GET",p+"/expenses/"+exp.ID,token,nil,200));got.DistanceUnit!=db.MILES{t.Fatal("zero enum update lost")}
	body["distanceUnit"]=99
	h.request(t,"PUT",p,token,body,422)
	fillup["distanceUnit"]=99
	expense["distanceUnit"]=99
	h.request(t,"POST",p+"/fillups",token,fillup,422)
	h.request(t,"POST",p+"/expenses",token,expense,422)
	h.request(t,"PUT",p+"/fillups/"+km.ID,token,fillup,422)
	h.request(t,"PUT",p+"/expenses/"+exp.ID,token,expense,422)
	body["distanceUnit"]=nil
	h.request(t,"PUT",p,token,body,200)
	if getVehicle().DistanceUnit!=nil{t.Fatal("explicit null did not clear vehicle default")}
	delete(fillup,"distanceUnit")
	delete(expense,"distanceUnit")
	addFillup(db.KILOMETERS)
	addExpense(db.KILOMETERS)
	body["registration"]="UNIT-2"
	body["distanceUnit"]=0
	explicit:=decode[db.Vehicle](t,h.request(t,"POST","/vehicles",token,body,201))
	if explicit.DistanceUnit==nil||*explicit.DistanceUnit!=db.MILES{t.Fatal("miles default not persisted")}
}
