//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'share_link.g.dart';

/// ShareLink
///
/// Properties:
/// * [id] 
/// * [spaceId] 
/// * [nodeId] - The shared node; the link follows it across renames and moves.
/// * [kind] 
/// * [name] 
/// * [path] - Current path of the target; empty when it is no longer in the drive.
/// * [status] - `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
/// * [hasPassword] 
/// * [maxDownloads] - 0 means unlimited.
/// * [downloads] 
/// * [allowDownload] 
/// * [allowFederation] - Another e-drive may claim the link (paste it in its Import view); the link is then consumed.
/// * [role] - What an e-drive that claims the link may do (viewer by default).
/// * [claimedAt] - When another e-drive consumed the link.
/// * [expiresAt] 
/// * [createdAt] 
/// * [lastAccessAt] 
/// * [revokedAt] 
/// * [token] - Only in the answers of `createLink` and `rotateLinkToken`; cannot be read again.
/// * [url] - Full address built from the host of the request; same rule as `token`.
@BuiltValue()
abstract class ShareLink implements Built<ShareLink, ShareLinkBuilder> {
  @BuiltValueField(wireName: r'id')
  String get id;

  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  /// The shared node; the link follows it across renames and moves.
  @BuiltValueField(wireName: r'node_id')
  String get nodeId;

  @BuiltValueField(wireName: r'kind')
  ShareLinkKindEnum get kind;
  // enum kindEnum {  file,  folder,  };

  @BuiltValueField(wireName: r'name')
  String get name;

  /// Current path of the target; empty when it is no longer in the drive.
  @BuiltValueField(wireName: r'path')
  String get path;

  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueField(wireName: r'status')
  ShareLinkStatusEnum get status;
  // enum statusEnum {  active,  expired,  revoked,  exhausted,  broken,  consumed,  };

  @BuiltValueField(wireName: r'has_password')
  bool get hasPassword;

  /// 0 means unlimited.
  @BuiltValueField(wireName: r'max_downloads')
  int get maxDownloads;

  @BuiltValueField(wireName: r'downloads')
  int get downloads;

  @BuiltValueField(wireName: r'allow_download')
  bool get allowDownload;

  /// Another e-drive may claim the link (paste it in its Import view); the link is then consumed.
  @BuiltValueField(wireName: r'allow_federation')
  bool get allowFederation;

  /// What an e-drive that claims the link may do (viewer by default).
  @BuiltValueField(wireName: r'role')
  ShareLinkRoleEnum get role;
  // enum roleEnum {  viewer,  editor,  };

  /// When another e-drive consumed the link.
  @BuiltValueField(wireName: r'claimed_at')
  DateTime? get claimedAt;

  @BuiltValueField(wireName: r'expires_at')
  DateTime get expiresAt;

  @BuiltValueField(wireName: r'created_at')
  DateTime get createdAt;

  @BuiltValueField(wireName: r'last_access_at')
  DateTime? get lastAccessAt;

  @BuiltValueField(wireName: r'revoked_at')
  DateTime? get revokedAt;

  /// Only in the answers of `createLink` and `rotateLinkToken`; cannot be read again.
  @BuiltValueField(wireName: r'token')
  String? get token;

  /// Full address built from the host of the request; same rule as `token`.
  @BuiltValueField(wireName: r'url')
  String? get url;

  ShareLink._();

  factory ShareLink([void updates(ShareLinkBuilder b)]) = _$ShareLink;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ShareLinkBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ShareLink> get serializer => _$ShareLinkSerializer();
}

class _$ShareLinkSerializer implements PrimitiveSerializer<ShareLink> {
  @override
  final Iterable<Type> types = const [ShareLink, _$ShareLink];

  @override
  final String wireName = r'ShareLink';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ShareLink object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'id';
    yield serializers.serialize(
      object.id,
      specifiedType: const FullType(String),
    );
    yield r'space_id';
    yield serializers.serialize(
      object.spaceId,
      specifiedType: const FullType(String),
    );
    yield r'node_id';
    yield serializers.serialize(
      object.nodeId,
      specifiedType: const FullType(String),
    );
    yield r'kind';
    yield serializers.serialize(
      object.kind,
      specifiedType: const FullType(ShareLinkKindEnum),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'path';
    yield serializers.serialize(
      object.path,
      specifiedType: const FullType(String),
    );
    yield r'status';
    yield serializers.serialize(
      object.status,
      specifiedType: const FullType(ShareLinkStatusEnum),
    );
    yield r'has_password';
    yield serializers.serialize(
      object.hasPassword,
      specifiedType: const FullType(bool),
    );
    yield r'max_downloads';
    yield serializers.serialize(
      object.maxDownloads,
      specifiedType: const FullType(int),
    );
    yield r'downloads';
    yield serializers.serialize(
      object.downloads,
      specifiedType: const FullType(int),
    );
    yield r'allow_download';
    yield serializers.serialize(
      object.allowDownload,
      specifiedType: const FullType(bool),
    );
    yield r'allow_federation';
    yield serializers.serialize(
      object.allowFederation,
      specifiedType: const FullType(bool),
    );
    yield r'role';
    yield serializers.serialize(
      object.role,
      specifiedType: const FullType(ShareLinkRoleEnum),
    );
    yield r'claimed_at';
    yield object.claimedAt == null ? null : serializers.serialize(
      object.claimedAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    yield r'expires_at';
    yield serializers.serialize(
      object.expiresAt,
      specifiedType: const FullType(DateTime),
    );
    yield r'created_at';
    yield serializers.serialize(
      object.createdAt,
      specifiedType: const FullType(DateTime),
    );
    yield r'last_access_at';
    yield object.lastAccessAt == null ? null : serializers.serialize(
      object.lastAccessAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    yield r'revoked_at';
    yield object.revokedAt == null ? null : serializers.serialize(
      object.revokedAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    if (object.token != null) {
      yield r'token';
      yield serializers.serialize(
        object.token,
        specifiedType: const FullType(String),
      );
    }
    if (object.url != null) {
      yield r'url';
      yield serializers.serialize(
        object.url,
        specifiedType: const FullType(String),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    ShareLink object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ShareLinkBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.id = valueDes;
          break;
        case r'space_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceId = valueDes;
          break;
        case r'node_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.nodeId = valueDes;
          break;
        case r'kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(ShareLinkKindEnum),
          ) as ShareLinkKindEnum;
          result.kind = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.path = valueDes;
          break;
        case r'status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(ShareLinkStatusEnum),
          ) as ShareLinkStatusEnum;
          result.status = valueDes;
          break;
        case r'has_password':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.hasPassword = valueDes;
          break;
        case r'max_downloads':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.maxDownloads = valueDes;
          break;
        case r'downloads':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.downloads = valueDes;
          break;
        case r'allow_download':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.allowDownload = valueDes;
          break;
        case r'allow_federation':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.allowFederation = valueDes;
          break;
        case r'role':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(ShareLinkRoleEnum),
          ) as ShareLinkRoleEnum;
          result.role = valueDes;
          break;
        case r'claimed_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.claimedAt = valueDes;
          break;
        case r'expires_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.expiresAt = valueDes;
          break;
        case r'created_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.createdAt = valueDes;
          break;
        case r'last_access_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.lastAccessAt = valueDes;
          break;
        case r'revoked_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.revokedAt = valueDes;
          break;
        case r'token':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.token = valueDes;
          break;
        case r'url':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.url = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ShareLink deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ShareLinkBuilder();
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

class ShareLinkKindEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'file')
  static const ShareLinkKindEnum file = _$shareLinkKindEnum_file;
  @BuiltValueEnumConst(wireName: r'folder')
  static const ShareLinkKindEnum folder = _$shareLinkKindEnum_folder;

  static Serializer<ShareLinkKindEnum> get serializer => _$shareLinkKindEnumSerializer;

  const ShareLinkKindEnum._(String name): super(name);

  static BuiltSet<ShareLinkKindEnum> get values => _$shareLinkKindEnumValues;
  static ShareLinkKindEnum valueOf(String name) => _$shareLinkKindEnumValueOf(name);
}

class ShareLinkStatusEnum extends EnumClass {

  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'active')
  static const ShareLinkStatusEnum active = _$shareLinkStatusEnum_active;
  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'expired')
  static const ShareLinkStatusEnum expired = _$shareLinkStatusEnum_expired;
  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'revoked')
  static const ShareLinkStatusEnum revoked = _$shareLinkStatusEnum_revoked;
  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'exhausted')
  static const ShareLinkStatusEnum exhausted = _$shareLinkStatusEnum_exhausted;
  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'broken')
  static const ShareLinkStatusEnum broken = _$shareLinkStatusEnum_broken;
  /// `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
  @BuiltValueEnumConst(wireName: r'consumed')
  static const ShareLinkStatusEnum consumed = _$shareLinkStatusEnum_consumed;

  static Serializer<ShareLinkStatusEnum> get serializer => _$shareLinkStatusEnumSerializer;

  const ShareLinkStatusEnum._(String name): super(name);

  static BuiltSet<ShareLinkStatusEnum> get values => _$shareLinkStatusEnumValues;
  static ShareLinkStatusEnum valueOf(String name) => _$shareLinkStatusEnumValueOf(name);
}

class ShareLinkRoleEnum extends EnumClass {

  /// What an e-drive that claims the link may do (viewer by default).
  @BuiltValueEnumConst(wireName: r'viewer')
  static const ShareLinkRoleEnum viewer = _$shareLinkRoleEnum_viewer;
  /// What an e-drive that claims the link may do (viewer by default).
  @BuiltValueEnumConst(wireName: r'editor')
  static const ShareLinkRoleEnum editor = _$shareLinkRoleEnum_editor;

  static Serializer<ShareLinkRoleEnum> get serializer => _$shareLinkRoleEnumSerializer;

  const ShareLinkRoleEnum._(String name): super(name);

  static BuiltSet<ShareLinkRoleEnum> get values => _$shareLinkRoleEnumValues;
  static ShareLinkRoleEnum valueOf(String name) => _$shareLinkRoleEnumValueOf(name);
}

