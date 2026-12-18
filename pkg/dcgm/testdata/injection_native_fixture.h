/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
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
 */

#ifndef GO_DCGM_INJECTION_NATIVE_FIXTURE_H
#define GO_DCGM_INJECTION_NATIVE_FIXTURE_H

#include "dcgm_test_apis.h"
#include "dcgm_structs_internal.h"

#define INJECTION_FIXTURE_HANDLE_ID 0x1A2B3C4D
#define INJECTION_FIXTURE_HANDLE ((dcgmHandle_t)INJECTION_FIXTURE_HANDLE_ID)
#define INJECTION_FIXTURE_FIRST_ID 100

void dcgmInjectionFixtureReset(void);
void dcgmInjectionFixtureSetResult(int status);
void dcgmInjectionFixtureSetReturnedCount(unsigned int count);
const char *dcgmInjectionFixtureCallLog(void);
unsigned int dcgmInjectionFixtureCreateRequestCount(void);
const dcgmMigHierarchyInfo_t *dcgmInjectionFixtureCreateRequestEntry(unsigned int index);
unsigned int dcgmInjectionFixtureInjectGroup(void);
unsigned int dcgmInjectionFixtureInjectEntity(void);
const dcgmInjectFieldValue_t *dcgmInjectionFixtureInjectValue(void);
const dcgmSetNvLinkLinkState_v1 *dcgmInjectionFixtureLinkStateRequest(void);

#endif /* GO_DCGM_INJECTION_NATIVE_FIXTURE_H */
