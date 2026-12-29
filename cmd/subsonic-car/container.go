//go:build container

package main

// Only the image build listens beyond loopback, inside Docker's bridge network.
const containerBuild = true
