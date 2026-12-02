// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import "bytes"

// testKey is a k_dev for tests: any 32 octets that are not all zero.
func testKey() []byte { return bytes.Repeat([]byte{7}, 32) }

func testID() []byte { return []byte{9, 8, 7, 6, 5, 4, 3, 2} }
