package service

import "time"

const healthSampleMaxAge = 30 * time.Second

type healthPolicy struct {
	lastSample time.Time
	windows    map[string]healthWindow
}

type healthWindow struct {
	since, healthySince time.Time
	degraded            bool
}

type healthSignal struct {
	failing, recovered, confirmed bool
}

func (p *healthPolicy) sustained(metric string, hold time.Duration) bool {
	w, exists := p.windows[metric]
	return exists && p.lastSample.Sub(w.since) >= hold
}

func (p *healthPolicy) evaluate(s healthSample) InstanceHealth {
	h := InstanceHealth{
		Status: "healthy", SampledAt: s.at.Unix(), Issues: []healthIssue{},
		PostgreSQL: s.postgresql, Redis: s.redis,
	}
	if p.windows == nil {
		p.windows = map[string]healthWindow{"service": {since: s.at, degraded: true}}
	}
	// A gap cannot count as either sustained overload or continuous recovery.
	if !p.lastSample.IsZero() && s.at.Sub(p.lastSample) > healthSampleMaxAge {
		for metric, window := range p.windows {
			if !window.degraded {
				delete(p.windows, metric)
				continue
			}
			window.healthySince = time.Time{}
			p.windows[metric] = window
		}
		p.windows["sampling"] = healthWindow{since: p.lastSample.Add(healthSampleMaxAge), degraded: true}
	}
	p.lastSample = s.at
	p.observe(&h, "service", healthSignal{recovered: true}, 3*time.Minute)
	p.observe(&h, "sampling", healthSignal{
		failing: !s.samplingOK, recovered: s.samplingOK,
		confirmed: p.sustained("sampling", healthSampleMaxAge),
	}, 3*time.Minute)

	for _, rule := range []struct {
		metric         string
		usage          *float64
		high, low      float64
		hold, recovery time.Duration
	}{
		{"cpu", &s.cpu, 90, 70, time.Minute, 5 * time.Minute},
		{"memory", &s.memory, 90, 80, 30 * time.Second, 5 * time.Minute},
		{"upload", s.upload, 85, 65, 30 * time.Second, 15 * time.Minute},
		{"download", s.download, 85, 65, 30 * time.Second, 15 * time.Minute},
	} {
		if !s.samplingOK {
			// Unknown usage is neither an overload sample nor proof of recovery.
			p.observe(&h, rule.metric, healthSignal{}, rule.recovery)
			continue
		}
		if rule.usage == nil {
			delete(p.windows, rule.metric) // No limit configured for this direction.
			continue
		}
		p.observe(&h, rule.metric, healthSignal{
			failing: *rule.usage >= rule.high, recovered: *rule.usage <= rule.low,
			confirmed: p.sustained(rule.metric, rule.hold),
		}, rule.recovery)
	}
	for _, probe := range []struct {
		metric string
		result *dependencyHealth
	}{
		{"postgresql", &s.postgresql},
		{"redis", s.redis},
	} {
		if probe.result == nil {
			delete(p.windows, probe.metric)
			continue
		}
		p.observe(&h, probe.metric, healthSignal{
			failing: !probe.result.OK, recovered: probe.result.OK,
			confirmed: probe.result.ConsecutiveFailures >= 2,
		}, 3*time.Minute)
	}
	return h
}

// Once degraded, only a continuous run below the lower threshold clears the issue.
func (p *healthPolicy) observe(h *InstanceHealth, metric string, signal healthSignal, recovery time.Duration) {
	now := p.lastSample
	w := p.windows[metric]
	if !w.degraded {
		if !signal.failing {
			delete(p.windows, metric)
			return
		}
		if w.since.IsZero() {
			w.since = now
		}
		w.degraded = signal.confirmed
	}
	issue := healthIssue{Metric: metric, Since: w.since.Unix(), RecoverySeconds: int64(recovery / time.Second)}
	switch {
	case !w.degraded:
		issue.Status = "warning"
		if h.Status == "healthy" {
			h.Status = "warning"
		}
	case !signal.recovered:
		w.healthySince = time.Time{}
		issue.Status = "degraded"
		h.Status = "degraded"
	default:
		if w.healthySince.IsZero() {
			w.healthySince = now
		}
		elapsed := now.Sub(w.healthySince)
		if elapsed >= recovery {
			delete(p.windows, metric)
			return
		}
		issue.Status = "recovering"
		issue.HealthySeconds = int64(elapsed / time.Second)
		if h.Status != "degraded" {
			h.Status = "recovering"
		}
	}
	p.windows[metric] = w
	h.Issues = append(h.Issues, issue)
}
