//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_import

import 'package:one_of_serializer/any_of_serializer.dart';
import 'package:one_of_serializer/one_of_serializer.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/json_object.dart';
import 'package:built_value/serializer.dart';
import 'package:built_value/standard_json_plugin.dart';
import 'package:built_value/iso_8601_date_time_serializer.dart';
import 'package:e_drive_api/src/date_serializer.dart';
import 'package:e_drive_api/src/model/date.dart';

import 'package:e_drive_api/src/model/auth_state.dart';
import 'package:e_drive_api/src/model/claim_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/claim_device_pairing_request.dart';
import 'package:e_drive_api/src/model/error.dart';
import 'package:e_drive_api/src/model/inline_object1.dart';
import 'package:e_drive_api/src/model/poll_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/poll_device_pairing_request.dart';
import 'package:e_drive_api/src/model/version.dart';

part 'serializers.g.dart';

@SerializersFor([
  AuthState,
  ClaimDevicePairing200Response,
  ClaimDevicePairingRequest,
  Error,
  InlineObject1,
  PollDevicePairing200Response,
  PollDevicePairingRequest,
  Version,
])
Serializers serializers = (_$serializers.toBuilder()
      ..add(const OneOfSerializer())
      ..add(const AnyOfSerializer())
      ..add(const DateSerializer())
      ..add(Iso8601DateTimeSerializer()))
    .build();

Serializers standardSerializers =
    (serializers.toBuilder()..addPlugin(StandardJsonPlugin())).build();
