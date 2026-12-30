package context_test

import (
	"context"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"
	smf_context "github.com/free5gc/smf/internal/context"
	"github.com/free5gc/smf/pkg/factory"
)

const (
	geoSatDnn      = "internet"
	geoSatAN       = "GNodeB"
	geoSatANNodeID = "192.168.179.100"
	geoSatNodeA    = "192.168.179.1"
	geoSatNodeB    = "192.168.179.2"
)

func geoSatUPF(nodeID, dnai, cidr string) *factory.UPNode {
	return &factory.UPNode{
		Type:   "UPF",
		NodeID: nodeID,
		SNssaiInfos: []*factory.SnssaiUpfInfoItem{{
			SNssai: &models.Snssai{Sst: 1, Sd: "010203"},
			DnnUpfInfoList: []*factory.DnnUpfInfoItem{{
				Dnn:      geoSatDnn,
				DnaiList: []string{dnai},
				Pools:    []*factory.UEIPPool{{Cidr: cidr}},
			}},
		}},
	}
}

// A PDU session is anchored on the UPF serving the DNAI configured for the GEO satellite ID (TS 23.501 clause 5.43.2).
func TestAllocUeIPSelectsUPFByGeoSatelliteDnai(t *testing.T) {
	upi, err := smf_context.NewUserPlaneInformation(&factory.UserPlaneInformation{
		UPNodes: map[string]*factory.UPNode{
			geoSatAN: {Type: "AN", NodeID: geoSatANNodeID},
			"UPF-A":  geoSatUPF(geoSatNodeA, "dnai-terrestrial", "10.80.0.0/24"),
			"UPF-B":  geoSatUPF(geoSatNodeB, "dnai-geo-1", "10.81.0.0/24"),
		},
		Links: []*factory.UPLink{{A: geoSatAN, B: "UPF-A"}, {A: geoSatAN, B: "UPF-B"}},
	})
	require.NoError(t, err)
	for _, upf := range upi.UPFs {
		upf.UPF.EstablishAssociation(context.Background())
	}
	smf_context.GetSelf().UserPlaneInformation = upi
	factory.SmfConfig = &factory.Config{Configuration: &factory.Configuration{
		GeoSatelliteDnai: map[string]string{"geo-1": "dnai-geo-1", "geo-2": "dnai-unserved"},
	}}

	alloc := func(geoSatelliteId string) *smf_context.SMContext {
		smContext := &smf_context.SMContext{
			Smf_PDUSess_SmContextCreateData: &models.Smf_PDUSess_SmContextCreateData{
				Dnn:            geoSatDnn,
				SNssai:         &models.Snssai{Sst: 1, Sd: "010203"},
				GeoSatelliteId: geoSatelliteId,
			},
			Log: logrus.NewEntry(logrus.New()),
		}
		require.NoError(t, smContext.AllocUeIP())
		return smContext
	}

	t.Run("mapped satellite selects its DNAI", func(t *testing.T) {
		smContext := alloc("geo-1")
		require.Equal(t, "UPF-B", upi.GetUPFNameByIp(smContext.SelectedUPF.NodeID.ResolveNodeIdToIp().String()))
		require.Equal(t, "dnai-geo-1", smContext.SelectionParam.Dnai)
	})

	t.Run("satellite without a mapping keeps the default selection", func(t *testing.T) {
		smContext := alloc("geo-unmapped")
		require.Empty(t, smContext.SelectionParam.Dnai)
	})

	t.Run("no satellite ID keeps the default selection", func(t *testing.T) {
		require.Empty(t, alloc("").SelectionParam.Dnai)
	})

	t.Run("mapped DNAI no UPF serves falls back to the default selection", func(t *testing.T) {
		smContext := alloc("geo-2")
		require.Empty(t, smContext.SelectionParam.Dnai)
		require.NotNil(t, smContext.SelectedUPF)
	})
}

func TestUpdateGeoSatelliteId(t *testing.T) {
	smContext := &smf_context.SMContext{
		Smf_PDUSess_SmContextCreateData: &models.Smf_PDUSess_SmContextCreateData{GeoSatelliteId: "geo-1"},
	}
	smContext.UpdateGeoSatelliteId("")
	require.Equal(t, "geo-1", smContext.GeoSatelliteId)
	smContext.UpdateGeoSatelliteId("geo-2")
	require.Equal(t, "geo-2", smContext.GeoSatelliteId)

	(&smf_context.SMContext{}).UpdateGeoSatelliteId("geo-1")
}
