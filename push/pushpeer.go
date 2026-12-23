/*
 * Copyright 2011 Nan Deng
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

// Package push contains generic abstractions for working with push service providers, delivery points, etc.
package push

import (
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
)

// Fields in FixedData, found in each DeliveryPoint.
const (
	Service    = "service"
	Subscriber = "subscriber"
	// Fields which may or may not be in VolatileData of any DeliveryPoint
	// DeviceID is used by **clients of** uniqush to uniquely identify the device which a given DeliveryPoint corresponds to. This can be real or fictional, and does not affect uniqush's behavior in any way.
	// It is useful when you have multiple apps, and need to know if they're on the same device.
	DeviceID    = "devid"
	OldDeviceID = "old_devid" // Hack specific to our company. We changed our device ids.
	// SubscribeDate is optional, can be used by clients for seeing the most recent date when a DP was added. This is a unix timestamp.
	SubscribeDate = "subscribe_date"
	// AppVersion is optional. It should be a dot separated string of numbers, representing the version of the iOS/android/amazon app, at the last time a given subscription was added. It may be used for deciding whether to push.
	// TODO: Allow clients to specify version ranges?
	AppVersion = "app_version"
	Locale     = "locale"
)

// PushPeer implements common functionality for pushes. Other structs in this module include this struct.
type PushPeer struct { //nolint:revive
	m               sync.Mutex // Enforces that there are no data races on Name() in multi push.
	name            string
	pushServiceType PushServiceType
	// VolatileData contains data about a push peer that may be changed by clients.
	VolatileData map[string]string
	// FixedData contains unchanging data about a push peer. FixedData is used to generate the identifier for this PushPeer.
	FixedData map[string]string
}

// PushServiceName is the name push service type this object uses (apns, gcm, etc.)
func (p *PushPeer) PushServiceName() string {
	return p.pushServiceType.Name()
}

func (p *PushPeer) String() string {
	ret := "push service type: "
	ret += p.pushServiceType.Name()
	ret += "\nFixed Data:\n"

	for k, v := range p.FixedData {
		ret += k + ": " + v + "\n"
	}
	ret += "\n"
	return ret
}

// InitPushPeer initializes fields of the base struct PushPeer
func (p *PushPeer) InitPushPeer() {
	p.pushServiceType = nil
	p.VolatileData = make(map[string]string, 2)
	p.FixedData = make(map[string]string, 2)
}

// Name returns a deterministic name based on the JSON encoded FixedData value.
// This will not change unexpectedly between uniqush-push releases.
func (p *PushPeer) Name() string {
	p.m.Lock()
	defer p.m.Unlock()
	if p.name != "" {
		return p.name
	}
	hash := sha1.New()
	if p.FixedData == nil {
		return ""
	}
	// https://golang.org/pkg/encoding/json/#Marshal says that this is deterministic:
	//
	// > The map's key type must either be a string, an integer type, or implement encoding.TextMarshaler.
	// > The map keys are sorted and used as JSON object keys
	b, _ := json.Marshal(p.FixedData)
	hash.Write(b)
	h := make([]byte, 0, 64)
	p.name = fmt.Sprintf("%s:%x", p.pushServiceType.Name(), hash.Sum(h))
	return p.name
}

// Marshal serializes the structure embedding this push peer as JSON, for use storing this in the database or returning within an API response.
func (p *PushPeer) Marshal() []byte {
	if p.pushServiceType == nil {
		return nil
	}
	s := make([]map[string]string, 2)
	s[0] = p.FixedData
	s[1] = p.VolatileData
	b, err := json.Marshal(s)
	if err != nil {
		return nil
	}
	str := p.pushServiceType.Name() + ":" + string(b)
	return []byte(str)
}

// Unmarshal unserializes the structure embedding this push peer from JSON (which was retrieved from the database).
func (p *PushPeer) Unmarshal(value []byte) error {
	//var f interface{}

	var f []map[string]string

	err := json.Unmarshal(value, &f)
	if err != nil {
		//fmt.Printf("Error Unmarshal: %v\n", err)
		return err
	}

	if len(f) < 2 {
		return errors.New("Invalid Push Peer")
	}

	p.FixedData = f[0]
	p.VolatileData = f[1]

	return nil
}

// DeliveryPoint contains information about a user+app+device. It contains the information about that combination needed to send pushes.
type DeliveryPoint struct {
	PushPeer
}

// NewEmptyDeliveryPoint initializes the data structures of this delivery point, which will be populated by the caller.
func NewEmptyDeliveryPoint() *DeliveryPoint {
	ret := new(DeliveryPoint)
	ret.InitPushPeer()
	return ret
}

// AddCommonData adds both mandatory and optional data, which could be present in a delivery point for any push service type. On failure, returns an error.
func (dp *DeliveryPoint) AddCommonData(kv map[string]string) error {
	err := dp.addFixedData(kv)
	if err != nil {
		return err
	}

	return dp.addVolatileData(kv)
}

// addFixedData adds mandatory data which could be present in a delivery point for any push service type. On failure, returns an error.
func (dp *DeliveryPoint) addFixedData(kv map[string]string) error {
	if service, ok := kv["service"]; ok && len(service) > 0 {
		dp.FixedData["service"] = service
	} else {
		return errors.New("NoService")
	}
	if sub, ok := kv["subscriber"]; ok && len(sub) > 0 {
		dp.FixedData["subscriber"] = sub
	} else {
		return errors.New("NoSubscriber")
	}
	return nil
}

// addVolatileData adds optional data which could be present in a delivery point for any push service type. On failure, returns an error.
func (dp *DeliveryPoint) addVolatileData(kv map[string]string) error {
	// Add subscribe_date, which must be a unix timestamp
	if subscribeDate, ok := kv[SubscribeDate]; ok && len(subscribeDate) > 0 {
		if _, err := strconv.ParseFloat(subscribeDate, 64); err != nil {
			return fmt.Errorf("Invalid subscribe_date %q, expected a unix timestamp: %v", subscribeDate, err)
		}
		dp.VolatileData[SubscribeDate] = subscribeDate
	}
	// Add any volatile fields with no validation
	for _, field := range []string{DeviceID, OldDeviceID, AppVersion, Locale} {
		if value, ok := kv[field]; ok && len(value) > 0 {
			dp.VolatileData[field] = value
		}
	}
	return nil
}

// PushServiceProvider contains the data needed to send pushes to an external push notifications service provider (certificates, pushservicetype, server address, etc.).
type PushServiceProvider struct { //nolint:revive
	PushPeer
}

// NewEmptyPushServiceProvider initializes the data structures of this push service provider, which will be populated by the caller.
func NewEmptyPushServiceProvider() *PushServiceProvider {
	psp := new(PushServiceProvider)
	psp.InitPushPeer()
	return psp
}

// Clone returns a copy whose data can be changed without affecting psp.
func (psp *PushServiceProvider) Clone() *PushServiceProvider {
	clone := NewEmptyPushServiceProvider()
	clone.pushServiceType = psp.pushServiceType
	maps.Copy(clone.FixedData, psp.FixedData)
	maps.Copy(clone.VolatileData, psp.VolatileData)
	return clone
}

// IsSamePSP returns whether or not the name, FixedData, and VolatileData of two PSPs are identical.
func IsSamePSP(a *PushServiceProvider, b *PushServiceProvider) bool {
	if a.Name() != b.Name() {
		return false
	}
	if len(a.VolatileData) != len(b.VolatileData) {
		return false
	}
	for k, v := range a.VolatileData {
		if b.VolatileData[k] != v {
			return false
		}
	}
	return true
}

// UnserializeSubscription unserializes the data (of the form "<pushservicetype>:{...}") about a user's subscription, to be returned to uniqush's clients.
func UnserializeSubscription(data []byte) (map[string]string, error) {
	parts := strings.SplitN(string(data), ":", 2)

	if len(parts) != 2 {
		return nil, fmt.Errorf("UnserializeSubscription() Bad data, no ':' to split on")
	}

	var f []map[string]string
	err := json.Unmarshal([]byte(parts[1]), &f)
	if err != nil {
		return nil, err
	}

	if len(f) > 0 {
		sub := f[0]
		sub["pushservicetype"] = parts[0]
		delete(sub, "subscriber")
		if len(f) > 1 {
			volatileData := f[1]
			if devid, ok := volatileData[DeviceID]; ok && len(devid) > 0 {
				sub[DeviceID] = devid
			}
			if devid, ok := volatileData[OldDeviceID]; ok && len(devid) > 0 {
				sub[OldDeviceID] = devid
			}
			if subscribeDate, ok := volatileData[SubscribeDate]; ok && len(subscribeDate) > 0 {
				sub[SubscribeDate] = subscribeDate
			}
			if appVersion, ok := volatileData[AppVersion]; ok && len(appVersion) > 0 {
				sub[AppVersion] = appVersion
			}
		}

		return sub, nil
	}

	return nil, fmt.Errorf("UnserializeSubscription() Invalid data")
}
