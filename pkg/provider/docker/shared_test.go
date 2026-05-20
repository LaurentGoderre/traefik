package docker

import (
	"context"
	"strconv"
	"testing"

	docker "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/swarm"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_getPort_docker(t *testing.T) {
	testCases := []struct {
		desc       string
		container  docker.ContainerJSON
		serverPort string
		expected   string
	}{
		{
			desc:      "no binding, no server port label",
			container: containerJSON(name("foo")),
			expected:  "",
		},
		{
			desc: "binding, no server port label",
			container: containerJSON(ports(nat.PortMap{
				"80/tcp": {},
			})),
			expected: "80",
		},
		{
			desc: "binding, multiple ports, no server port label",
			container: containerJSON(ports(nat.PortMap{
				"80/tcp":  {},
				"443/tcp": {},
			})),
			expected: "80",
		},
		{
			desc:       "no binding, server port label",
			container:  containerJSON(),
			serverPort: "8080",
			expected:   "8080",
		},
		{
			desc: "binding, server port label",
			container: containerJSON(
				ports(nat.PortMap{
					"80/tcp": {},
				})),
			serverPort: "8080",
			expected:   "8080",
		},
		{
			desc: "binding, multiple ports, server port label",
			container: containerJSON(ports(nat.PortMap{
				"8080/tcp": {},
				"80/tcp":   {},
			})),
			serverPort: "8080",
			expected:   "8080",
		},
		{
			desc: "binding with port range, no server port label",
			container: containerJSON(ports(nat.PortMap{
				"12000-13000/tcp": {},
			})),
			expected: "12000",
		},
		{
			desc: "binding with port range and lower discrete port, no server port label",
			container: containerJSON(ports(nat.PortMap{
				"12000-13000/tcp": {},
				"80/tcp":          {},
			})),
			expected: "80",
		},
		{
			desc: "binding with port range, server port label inside range",
			container: containerJSON(ports(nat.PortMap{
				"12000-13000/tcp": {},
			})),
			serverPort: "12500",
			expected:   "12500",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			dData := parseContainer(test.container)

			actual := getPort(dData, test.serverPort)
			assert.Equal(t, test.expected, actual)
		})
	}
}

func Test_expandPortRange(t *testing.T) {
	testCases := []struct {
		desc     string
		port     nat.Port
		expected []nat.Port
		wantErr  bool
	}{
		{
			desc:     "single tcp port",
			port:     "80/tcp",
			expected: []nat.Port{"80/tcp"},
		},
		{
			desc:     "single udp port",
			port:     "53/udp",
			expected: []nat.Port{"53/udp"},
		},
		{
			desc:     "tcp range",
			port:     "8000-8002/tcp",
			expected: []nat.Port{"8000/tcp", "8001/tcp", "8002/tcp"},
		},
		{
			desc:     "udp range",
			port:     "5000-5001/udp",
			expected: []nat.Port{"5000/udp", "5001/udp"},
		},
		{
			desc:     "single-port range",
			port:     "9000-9000/tcp",
			expected: []nat.Port{"9000/tcp"},
		},
		{
			desc:    "inverted range",
			port:    "9000-8000/tcp",
			wantErr: true,
		},
		{
			desc:    "non-numeric range start",
			port:    "abc-8000/tcp",
			wantErr: true,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			actual, err := expandPortRange(test.port)
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.expected, actual)
		})
	}
}

func Test_expandPortMap(t *testing.T) {
	t.Run("expands a tcp range and preserves bindings", func(t *testing.T) {
		bindings := []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "9000"}}
		got := expandPortMap(nat.PortMap{
			"12000-12002/tcp": bindings,
			"80/tcp":          {},
		})

		assert.Len(t, got, 4)
		assert.Contains(t, got, nat.Port("12000/tcp"))
		assert.Contains(t, got, nat.Port("12001/tcp"))
		assert.Contains(t, got, nat.Port("12002/tcp"))
		assert.Contains(t, got, nat.Port("80/tcp"))
		assert.Equal(t, bindings, got["12001/tcp"])
	})

	t.Run("drops malformed range without dropping siblings", func(t *testing.T) {
		got := expandPortMap(nat.PortMap{
			"bogus-range/tcp": {},
			"80/tcp":          {},
		})

		assert.Len(t, got, 1)
		assert.Contains(t, got, nat.Port("80/tcp"))
	})

	t.Run("passes through a regular port map unchanged", func(t *testing.T) {
		input := nat.PortMap{
			"80/tcp":  {},
			"443/tcp": {},
		}
		got := expandPortMap(input)

		assert.Equal(t, input, got)
	})
}

func Test_getPort_swarm(t *testing.T) {
	testCases := []struct {
		service    swarm.Service
		serverPort string
		networks   map[string]*docker.NetworkResource
		expected   string
	}{
		{
			service: swarmService(
				withEndpointSpec(modeDNSRR),
			),
			networks:   map[string]*docker.NetworkResource{},
			serverPort: "8080",
			expected:   "8080",
		},
	}

	for serviceID, test := range testCases {
		t.Run(strconv.Itoa(serviceID), func(t *testing.T) {
			t.Parallel()

			var p SwarmProvider
			require.NoError(t, p.Init())

			dData, err := p.parseService(context.Background(), test.service, test.networks)
			require.NoError(t, err)

			actual := getPort(dData, test.serverPort)
			assert.Equal(t, test.expected, actual)
		})
	}
}
