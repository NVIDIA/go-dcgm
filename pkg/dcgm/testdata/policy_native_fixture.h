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

#ifndef GO_DCGM_POLICY_NATIVE_FIXTURE_H
#define GO_DCGM_POLICY_NATIVE_FIXTURE_H

#include <stdint.h>

enum
{
    POLICY_FIXTURE_READ_ALL = 0,
    POLICY_FIXTURE_READ_THERMAL_ONLY = 1,
    POLICY_FIXTURE_READ_MISSING = 2,
    POLICY_FIXTURE_READ_FAILURE = 3,
};

enum
{
    POLICY_FIXTURE_CALL_GET = 1,
    POLICY_FIXTURE_CALL_SET = 2,
    POLICY_FIXTURE_CALL_REGISTER = 3,
};

void policyNativeFixtureReset(void);
void policyNativeFixtureSetReadMode(int mode);
uint32_t policyNativeFixtureExpectedVersion(void);
unsigned int policyNativeFixtureSetCalls(void);
unsigned int policyNativeFixtureGetCalls(void);
unsigned int policyNativeFixtureRegisterCalls(void);
unsigned int policyNativeFixtureUnregisterCalls(void);
int policyNativeFixtureLastGetCount(void);
uint32_t policyNativeFixtureLastSetVersion(void);
uint32_t policyNativeFixtureLastSetMode(void);
uint32_t policyNativeFixtureLastSetIsolation(void);
uint32_t policyNativeFixtureLastSetAction(void);
uint32_t policyNativeFixtureLastSetValidation(void);
uint32_t policyNativeFixtureLastSetCondition(void);
uint32_t policyNativeFixtureLastSetParameterTag(unsigned int index);
uint64_t policyNativeFixtureLastSetParameterLong(unsigned int index);
uint32_t policyNativeFixtureLastSetParameterBool(unsigned int index);
uint32_t policyNativeFixtureLastRegistrationCondition(void);
uint64_t policyNativeFixtureLastRegistrationData(void);
uint32_t policyNativeFixtureLastUnregistrationCondition(void);
uint64_t policyNativeFixtureLastUnregistrationGroup(void);
unsigned int policyNativeFixtureCallOrderCount(void);
int policyNativeFixtureCallOrderAt(unsigned int index);
int policyNativeFixtureDeliverXid(void);
int policyNativeFixtureDeliverXidForUserData(uint64_t userData);

#endif
