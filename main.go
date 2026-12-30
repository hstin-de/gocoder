package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"time"

	"hstin/gocoder/config"
	"hstin/gocoder/generate"
	"hstin/gocoder/geocoder"
	"hstin/gocoder/internal/goc"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

func StartServer() {
	startTime := time.Now()
	gCoder, err := geocoder.NewGeocoder(config.Database)

	if err != nil {
		log.Fatal(err)
	}
	defer gCoder.Close()

	fmt.Println("Time to initialize:", time.Since(startTime))

	if config.UnloadAfter > 0 {
		go func() {
			for range time.Tick(config.UnloadAfter) {
				if err := gCoder.Unload(); err != nil {
					log.Print("Unload failed: ", err)
				}
			}
		}()
	}

	if err := newApp(gCoder).Listen(":3000"); err != nil {
		log.Fatal(err)
	}
}

func newApp(gCoder *geocoder.Geocoder) *fiber.App {
	app := fiber.New()

	// The server does not check the whole file. A damaged record fails one
	// request instead of the process.
	app.Use(recover.New())

	// CORS Middleware
	app.Use(func(c *fiber.Ctx) error {
		c.Set("Access-Control-Allow-Origin", "*")
		c.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Set("Access-Control-Allow-Headers", "Origin, Content-Type, X-Auth-Token")
		return c.Next()
	})

	app.Get("/", func(c *fiber.Ctx) error {

		if !config.EnableForward {
			return c.JSON(fiber.Map{
				"error": "Forward search is disabled",
			})
		}

		q := c.Query("q")
		maxResults := c.QueryInt("max", 10)
		complete := c.QueryBool("complete", false)
		useCache := c.QueryBool("cache", true)
		lang := c.Query("lang", "name")

		if complete {
			maxResults = -1
		}

		if maxResults <= 0 || maxResults > 100 {
			// Avoid buffering both decoded nodes and the entire JSON response.
			// The writer must not retain Fiber's request buffers.
			found, rows := gCoder.StreamSearch(q, lang, maxResults)
			c.Set("X-Geocache", "MISS")
			c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
			c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
				if _, err := fmt.Fprintf(w, `{"found":%d,"results":[`, found); err != nil {
					return
				}
				encoder := json.NewEncoder(w)
				first := true
				for node := range rows {
					if !first {
						if err := w.WriteByte(','); err != nil {
							return
						}
					}
					first = false
					if err := encoder.Encode(node); err != nil {
						return
					}
				}
				_, _ = w.WriteString("]}")
			})
			return nil
		}

		result, cacheHit := gCoder.Search(q, maxResults, useCache, lang)
		if cacheHit {
			c.Set("X-Geocache", "HIT")
		} else {
			c.Set("X-Geocache", "MISS")
		}
		return c.JSON(result)
	})

	app.Get("/reverse", func(c *fiber.Ctx) error {

		if !config.EnableReverse {
			return c.JSON(fiber.Map{
				"error": "Reverse search is disabled",
			})
		}

		lat := c.Query("lat")
		lng := c.Query("lng")
		lang := c.Query("lang")

		latFloat, latErr := strconv.ParseFloat(lat, 64)
		lngFloat, lngErr := strconv.ParseFloat(lng, 64)
		if latErr != nil || lngErr != nil || math.IsNaN(latFloat) || math.IsNaN(lngFloat) || math.Abs(latFloat) > 90 || math.Abs(lngFloat) > 180 {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid coordinates"})
		}

		return c.JSON(gCoder.Reverse(latFloat, lngFloat, lang))
	})

	app.Get("/node/:id", func(c *fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid node ID"})
		}

		lang := c.Query("lang")

		node, ok := gCoder.LookupNode(id, lang)
		if !ok {
			return c.Status(404).JSON(fiber.Map{"error": "Node not found"})
		}
		return c.JSON(node)
	})

	return app
}

func main() {

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "convert":
		if len(os.Args) != 4 {
			printUsage()
			os.Exit(2)
		}
		if err := goc.Convert(os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
		log.Print("Created ", os.Args[3])
	case "verify":
		if len(os.Args) != 3 {
			printUsage()
			os.Exit(2)
		}
		file, err := os.Open(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		err = goc.Verify(file)
		file.Close()
		if err != nil {
			log.Fatal(err)
		}
		log.Print("Verified ", os.Args[2])
	case "generate":
		generate.GenerateDatabase()
	case "server":
		StartServer()
	default:
		fmt.Printf("Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf("Usage: %s <command> [options]\n", os.Args[0])
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  convert INPUT OUTPUT.goc        Convert a version 1 or 2 database")
	fmt.Println("  verify DATABASE.goc             Check a downloaded database completely")
	fmt.Println("  generate    Generate files or resources")
	fmt.Println("  server      Start the HTTP server")
	fmt.Println("")
}
