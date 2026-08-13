package main

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// unavailableID always answers 500 so the middleware's retry and 502 mapping can be
// demonstrated against a running stack, not only in unit tests.
const unavailableID = "0000000000000"

func newEngine() *gin.Engine {
	engine := gin.New()
	engine.Use(gin.Recovery())

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	engine.GET("/patient/search/:id", func(c *gin.Context) {
		id := c.Param("id")

		if id == unavailableID {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "upstream failure"})

			return
		}

		patient, found := patients[id]
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"message": "patient not found"})

			return
		}

		c.JSON(http.StatusOK, patient)
	})

	return engine
}

// patients is indexed by every identifier a patient can be looked up with, mirroring
// the upstream contract where {id} is either a national id or a passport id.
var patients = index(
	domain.HISPatient{
		FirstNameTH: "สมชาย", MiddleNameTH: "", LastNameTH: "ใจดี",
		FirstNameEN: "Somchai", MiddleNameEN: "", LastNameEN: "Jaidee",
		DateOfBirth: "1990-05-21", PatientHN: "HN-000123",
		NationalID: "1234567890123", PassportID: "",
		PhoneNumber: "0812345678", Email: "somchai.jaidee@example.com", Gender: "M",
	},
	domain.HISPatient{
		FirstNameTH: "สุดา", MiddleNameTH: "พร", LastNameTH: "รุ่งเรือง",
		FirstNameEN: "Suda", MiddleNameEN: "Porn", LastNameEN: "Rungruang",
		DateOfBirth: "1985-11-02", PatientHN: "HN-000456",
		NationalID: "9876543210987", PassportID: "",
		PhoneNumber: "0898765432", Email: "suda.r@example.com", Gender: "F",
	},
	domain.HISPatient{
		FirstNameTH: "", MiddleNameTH: "", LastNameTH: "",
		FirstNameEN: "John", MiddleNameEN: "Robert", LastNameEN: "Smith",
		DateOfBirth: "1978-01-30", PatientHN: "HN-000789",
		NationalID: "", PassportID: "AA1234567",
		PhoneNumber: "0851112222", Email: "john.smith@example.com", Gender: "M",
	},
	domain.HISPatient{
		FirstNameTH: "อรทัย", MiddleNameTH: "", LastNameTH: "ใจดี",
		FirstNameEN: "Orathai", MiddleNameEN: "", LastNameEN: "Jaidee",
		DateOfBirth: "2001-07-14", PatientHN: "HN-000234",
		NationalID: "1122334455667", PassportID: "BB7654321",
		PhoneNumber: "0801234567", Email: "orathai.j@example.com", Gender: "F",
	},
	domain.HISPatient{
		FirstNameTH: "ประยุทธ", MiddleNameTH: "", LastNameTH: "แสงทอง",
		FirstNameEN: "Prayut", MiddleNameEN: "", LastNameEN: "Sangthong",
		DateOfBirth: "1964-03-09", PatientHN: "HN-000567",
		NationalID: "5544332211009", PassportID: "",
		PhoneNumber: "0877778888", Email: "prayut.s@example.com", Gender: "M",
	},
)

func index(records ...domain.HISPatient) map[string]domain.HISPatient {
	indexed := make(map[string]domain.HISPatient, len(records)*2)

	for _, record := range records {
		if record.NationalID != "" {
			indexed[record.NationalID] = record
		}

		if record.PassportID != "" {
			indexed[record.PassportID] = record
		}
	}

	return indexed
}
