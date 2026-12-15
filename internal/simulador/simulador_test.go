package simulador

import (
	"context"
	"testing"
	"time"
)

func TestValidar(t *testing.T) {
	valida := Config{URL: "http://localhost:8080", Clientes: 10, Stock: 5, Precio: 1}
	if err := validar(valida); err != nil {
		t.Fatalf("configuración válida rechazada: %v", err)
	}
	invalidas := map[string]func(c *Config){
		"sin URL":             func(c *Config) { c.URL = " " },
		"0 clientes":          func(c *Config) { c.Clientes = 0 },
		"demasiados clientes": func(c *Config) { c.Clientes = MaxClientes + 1 },
		"stock negativo":      func(c *Config) { c.Stock = -1 },
		"stock excesivo":      func(c *Config) { c.Stock = MaxStock + 1 },
		"precio 0":            func(c *Config) { c.Precio = 0 },
	}
	for nombre, modificar := range invalidas {
		c := valida
		modificar(&c)
		if err := validar(c); err == nil {
			t.Errorf("%s: se esperaba error", nombre)
		}
	}
	if _, err := Ejecutar(context.Background(), Config{}); err == nil {
		t.Error("Ejecutar con configuración vacía debería fallar")
	}
}

func TestResultado_Correcto(t *testing.T) {
	bien := Resultado{Clientes: 100, StockInicial: 10, StockFinal: 0, Exitosas: 10, SinStockAlAgregar: 80, SinStockEnCheckout: 10}
	if !bien.Correcto() || bien.Esperadas() != 10 {
		t.Errorf("%+v debería ser correcto", bien)
	}
	casos := map[string]Resultado{
		"vendió de más":   {Clientes: 100, StockInicial: 10, StockFinal: -2, Exitosas: 12, SinStockAlAgregar: 88},
		"stock no cuadra": {Clientes: 100, StockInicial: 10, StockFinal: 1, Exitosas: 10, SinStockAlAgregar: 90},
		"vendió de menos": {Clientes: 100, StockInicial: 10, StockFinal: 1, Exitosas: 9, SinStockAlAgregar: 91},
		"hubo errores":    {Clientes: 100, StockInicial: 10, StockFinal: 0, Exitosas: 10, SinStockAlAgregar: 89, Errores: 1},
		"faltan clientes": {Clientes: 100, StockInicial: 10, StockFinal: 0, Exitosas: 10, SinStockAlAgregar: 50},
	}
	for nombre, r := range casos {
		if r.Correcto() {
			t.Errorf("%s: %+v no debería ser correcto", nombre, r)
		}
	}
	pocos := Resultado{Clientes: 5, StockInicial: 10, StockFinal: 5, Exitosas: 5}
	if !pocos.Correcto() || pocos.Esperadas() != 5 {
		t.Error("con menos clientes que stock, todos deberían comprar")
	}
}

func TestRendimientoYPercentiles(t *testing.T) {
	if (Resultado{Solicitudes: 300, Duracion: 0}).Rendimiento() != 0 {
		t.Error("con duración 0 el rendimiento debería ser 0")
	}
	if r := (Resultado{Solicitudes: 300, Duracion: time.Second}).Rendimiento(); r != 300 {
		t.Errorf("Rendimiento() = %v", r)
	}
	if p50, p95, maximo := percentiles(nil); p50 != 0 || p95 != 0 || maximo != 0 {
		t.Error("sin latencias los percentiles deberían ser 0")
	}
	var latencias []time.Duration
	for i := 100; i >= 1; i-- { // desordenadas a propósito
		latencias = append(latencias, time.Duration(i)*time.Millisecond)
	}
	p50, p95, maximo := percentiles(latencias)
	if p50 != 51*time.Millisecond || p95 != 96*time.Millisecond || maximo != 100*time.Millisecond {
		t.Errorf("percentiles = %v / %v / %v", p50, p95, maximo)
	}
	if latencias[0] != 100*time.Millisecond {
		t.Error("percentiles no debería reordenar el slice original")
	}
}
