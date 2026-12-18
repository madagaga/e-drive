//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'error.g.dart';

/// Error
///
/// Properties:
/// * [error] - English message, for logs and for a client that does not know the `code`.
/// * [code] - Stable identifier that clients translate. Most errors have one: `offline`, `suspended`, `scan_running`, `case_collision`, `name_taken`, `read_only`, `cross_space_not_supported`, `storage_full` (507), `invalid_name`, `not_found`, `conflict`, `invalid`, `invalid_json`, `nothing_to_update`, `unauthenticated`, `csrf`, `rate_limited` (429), `invalid_credentials`, `invalid_setup_token`, `setup_not_found`, `invalid_code`, `weak_password`, `reauth_required`, `locked`, `internal`. The set may grow: ignore an unknown code and show `error`. 
@BuiltValue()
abstract class Error implements Built<Error, ErrorBuilder> {
  /// English message, for logs and for a client that does not know the `code`.
  @BuiltValueField(wireName: r'error')
  String get error;

  /// Stable identifier that clients translate. Most errors have one: `offline`, `suspended`, `scan_running`, `case_collision`, `name_taken`, `read_only`, `cross_space_not_supported`, `storage_full` (507), `invalid_name`, `not_found`, `conflict`, `invalid`, `invalid_json`, `nothing_to_update`, `unauthenticated`, `csrf`, `rate_limited` (429), `invalid_credentials`, `invalid_setup_token`, `setup_not_found`, `invalid_code`, `weak_password`, `reauth_required`, `locked`, `internal`. The set may grow: ignore an unknown code and show `error`. 
  @BuiltValueField(wireName: r'code')
  String? get code;

  Error._();

  factory Error([void updates(ErrorBuilder b)]) = _$Error;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ErrorBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<Error> get serializer => _$ErrorSerializer();
}

class _$ErrorSerializer implements PrimitiveSerializer<Error> {
  @override
  final Iterable<Type> types = const [Error, _$Error];

  @override
  final String wireName = r'Error';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    Error object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'error';
    yield serializers.serialize(
      object.error,
      specifiedType: const FullType(String),
    );
    if (object.code != null) {
      yield r'code';
      yield serializers.serialize(
        object.code,
        specifiedType: const FullType(String),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    Error object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ErrorBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'error':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.error = valueDes;
          break;
        case r'code':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.code = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  Error deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ErrorBuilder();
    final serializedList = (serialized as Iterable<Object?>).toList();
    final unhandled = <Object?>[];
    _deserializeProperties(
      serializers,
      serialized,
      specifiedType: specifiedType,
      serializedList: serializedList,
      unhandled: unhandled,
      result: result,
    );
    return result.build();
  }
}

