```python
fake.postalcode_plus4()
# '73142-3060'

fake.country_code(representation="alpha-2")
# 'PK'

fake.random_digit_not_null_or_empty()
# ''

fake.military_dpo()
# 'Unit 0504 Box 3829'

fake.lexify(text="????", letters="abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
# 'sOzW'

fake.postcode()
# '54955-9991'

fake.zipcode_plus4()
# '99703-1605'

fake.latitude()
# Decimal('-70.401613')

fake.military_apo()
# 'PSC 6436, Box 0071'

fake.address()
# '94955 Angela Roads\nLake Jerome, AL 83849-5558'

fake.city_prefix()
# 'Port'

fake.zipcode()
# '55754'

fake.military_state()
# 'AE'

fake.military_ship()
# 'USNS'

fake.random_int(min=0, max=9999)
# 1409

fake.city()
# 'New Cindy'

fake.numerify(text="###")
# '149'

fake.building_number()
# '908'

fake.hexify(text="^^^^", upper=False)
# '3002'

fake.random_element(elements=('a', 'b', 'c'))
# 'a'

fake.random_sample(elements=('a', 'b', 'c'), length=None)
# ['a']

fake.geo_coordinate(center=None, radius=0.001)
# Decimal('-19.560262')

fake.street_name()
# 'Lindsey Heights'

fake.random_digit()
# 5

fake.random_sample_unique(elements=('a', 'b', 'c'), length=None)
# {'a', 'b'}

fake.street_suffix()
# 'Station'

fake.secondary_address()
# 'Suite 173'

fake.street_address()
# '4530 Henderson Inlet Apt. 496'

fake.random_digit_not_null()
# 5

fake.random_lowercase_letter()
# 'b'

fake.random_letter()
# 'j'

fake.randomize_nb_elements(number=10, le=False, ge=False, min=None, max=None)
# 12

fake.country()
# 'Heard Island and McDonald Islands'

fake.bothify(text="## ??", letters="abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
# '87 Hm'

fake.random_uppercase_letter()
# 'R'

fake.random_digit_or_empty()
# 8

fake.longitude()
# Decimal('-54.264304')

fake.postalcode()
# '51895'

fake.state()
# 'New York'

fake.city_suffix()
# 'haven'

fake.state_abbr()
# 'CO'

fake.random_number(digits=None, fix_len=False)
# 83

fake.license_plate()
# 'QI7 8368'

fake.bban()
# 'HKCH8485681633050'

fake.iban()
# 'GB37FALN1561760924791'

fake.bank_country()
# 'GB'

fake.ean(length=13)
# '9062233214013'

fake.ean13()
# '6984046866124'

fake.ean8()
# '86892131'

fake.rgb_css_color()
# 'rgb(142,115,120)'

fake.safe_color_name()
# 'purple'

fake.rgb_color()
# '78,202,51'

fake.color_name()
# 'DarkBlue'

fake.hex_color()
# '#25e698'

fake.safe_hex_color()
# '#bbdd00'

fake.bs()
# 'utilize viral web services'

fake.company_suffix()
# 'Inc'

fake.company()
# 'Camacho LLC'

fake.catch_phrase()
# 'Quality-focused asynchronous attitude'

fake.credit_card_provider(card_type=None)
# 'American Express'

fake.credit_card_number(card_type=None)
# '3560977627755437'

fake.credit_card_security_code(card_type=None)
# '754'

fake.credit_card_expire(start="now", end="+10y", date_format="%m/%y")
# '11/18'

fake.credit_card_full(card_type=None)
# 'Maestro\nKimberly Wood\n503896544957 06/21\nCVV: 138\n'

fake.cryptocurrency_code()
# 'ADA'

fake.currency_name()
# 'Israeli new shekel'

fake.currency_code()
# 'SZL'

fake.cryptocurrency_name()
# 'Decred'

fake.currency()
# ('BYR', 'Belarusian ruble')

fake.cryptocurrency()
# ('NMC', 'Namecoin')

fake.date_time_this_month(before_now=True, after_now=False, tzinfo=None)
# datetime.datetime(2018, 7, 1, 5, 28, 25)

fake.past_date(start_date="-30d", tzinfo=None)
# datetime.date(2018, 6, 27)

fake.date_object(end_datetime=None)
# datetime.date(2015, 4, 10)

fake.time(pattern="%H:%M:%S", end_datetime=None)
# '09:35:26'

fake.date_time(tzinfo=None, end_datetime=None)
# datetime.datetime(1985, 3, 12, 4, 52, 55)

fake.date_this_month(before_today=True, after_today=False)
# datetime.date(2018, 7, 8)

fake.century()
# 'XIV'

fake.time_series(start_date="-30d", end_date="now", precision=None, distrib=None, tzinfo=None)
# <generator object time_series at 0x7fc0537b9888>

fake.date(pattern="%Y-%m-%d", end_datetime=None)
# '1993-02-09'

fake.am_pm()
# 'AM'

fake.date_time_this_year(before_now=True, after_now=False, tzinfo=None)
# datetime.datetime(2018, 4, 21, 10, 0, 55)

fake.date_time_ad(tzinfo=None, end_datetime=None, start_datetime=None)
# datetime.datetime(1247, 10, 22, 23, 33, 48)

fake.future_datetime(end_date="+30d", tzinfo=None)
# datetime.datetime(2018, 7, 22, 2, 43, 37)

fake.date_time_this_century(before_now=True, after_now=False, tzinfo=None)
# datetime.datetime(2014, 10, 16, 17, 4, 41)

fake.month()
# '04'

fake.date_time_between_dates(datetime_start=None, datetime_end=None, tzinfo=None)
# datetime.datetime(2018, 7, 13, 19, 22, 51)

fake.date_time_this_decade(before_now=True, after_now=False, tzinfo=None)
# datetime.datetime(2011, 4, 30, 4, 59, 42)

fake.date_between_dates(date_start=None, date_end=None)
# datetime.date(2018, 7, 13)

fake.date_between(start_date="-30y", end_date="today")
# datetime.date(2010, 8, 4)

fake.date_this_century(before_today=True, after_today=False)
# datetime.date(2000, 4, 20)

fake.time_object(end_datetime=None)
# datetime.time(18, 7, 21)

fake.month_name()
# 'December'

fake.day_of_week()
# 'Thursday'

fake.past_datetime(start_date="-30d", tzinfo=None)
# datetime.datetime(2018, 7, 1, 11, 44, 48)

fake.date_this_decade(before_today=True, after_today=False)
# datetime.date(2011, 4, 26)

fake.date_of_birth(tzinfo=None, minimum_age=0, maximum_age=115)
# datetime.date(2014, 5, 25)

fake.future_date(end_date="+30d", tzinfo=None)
# datetime.date(2018, 8, 2)

fake.year()
# '1989'

fake.day_of_month()
# '30'

fake.unix_time(end_datetime=None, start_datetime=None)
# 614080849

fake.timezone()
# 'Africa/Johannesburg'

fake.iso8601(tzinfo=None, end_datetime=None)
# '1994-09-20T09:40:28'

fake.date_time_between(start_date="-30y", end_date="now", tzinfo=None)
# datetime.datetime(1991, 11, 2, 7, 48, 57)

fake.time_delta(end_datetime=None)
# datetime.timedelta(12758, 14643)

fake.date_this_year(before_today=True, after_today=False)
# datetime.date(2018, 4, 11)

fake.file_extension(category=None)
# 'txt'

fake.file_name(category=None, extension=None)
# 'girl.csv'

fake.unix_partition(prefix=None)
# '/dev/vdo0'

fake.file_path(depth=1, category=None, extension=None)
# '/stock/appear.mp4'

fake.mime_type(category=None)
# 'image/gif'

fake.unix_device(prefix=None)
# '/dev/vdl'

fake.ipv4(network=False, address_class=None, private=None)
# '84.68.199.207'

fake.ascii_company_email(*args, **kwargs)
# 'yvargas@hardy.com'

fake.ascii_safe_email(*args, **kwargs)
# 'whitewilliam@example.net'

fake.ipv4_public(network=False, address_class=None)
# '192.0.1.3'

fake.uri()
# 'http://marshall.com/'

fake.domain_word(*args, **kwargs)
# 'baker'

fake.free_email(*args, **kwargs)
# 'kgraham@hotmail.com'

fake.ascii_free_email(*args, **kwargs)
# 'edwardsmichael@yahoo.com'

fake.uri_path(deep=None)
# 'posts'

fake.uri_extension()
# '.html'

fake.ascii_email(*args, **kwargs)
# 'danielhall@parker.com'

fake.company_email(*args, **kwargs)
# 'hammondpeter@juarez.com'

fake.email(*args, **kwargs)
# 'qheath@gmail.com'

fake.image_url(width=None, height=None)
# 'https://placeholdit.imgix.net/~text?txtsize=55&txt=240x595&w=240&h=595'

fake.uri_page()
# 'register'

fake.free_email_domain(*args, **kwargs)
# 'yahoo.com'

fake.ipv4_private(network=False, address_class=None)
# '10.192.13.3'

fake.ipv6(network=False)
# '51f3:2c4b:f6c3:31be:bac6:474c:11bf:e319'

fake.safe_email(*args, **kwargs)
# 'qkidd@example.com'

fake.url(schemes=None)
# 'https://www.roberts.com/'

fake.tld()
# 'org'

fake.user_name(*args, **kwargs)
# 'qsimmons'

fake.ipv4_network_class()
# 'a'

fake.domain_name(*args, **kwargs)
# 'kirk.com'

fake.mac_address()
# 'f3:67:1e:f8:06:61'

fake.slug(*args, **kwargs)
# 'cost-challenge'

fake.isbn13(separator="-")
# '978-1-116-26254-4'

fake.isbn10(separator="-")
# '0-11-371184-0'

fake.job()
# 'Therapist, speech and language'

fake.words(nb=3, ext_word_list=None)
# ['laugh', 'lot', 'consumer']

fake.paragraph(nb_sentences=3, variable_nb_sentences=True, ext_word_list=None)
# ('Growth real myself understand break late. Fill ahead off thing include '
#  'organization surface. Worry over voice listen room station age knowledge.')

fake.text(max_nb_chars=200, ext_word_list=None)
# ('Area effort road herself form range mind. Against course blood beautiful '
#  'better democratic value.')

fake.sentences(nb=3, ext_word_list=None)
# [   'That final science join notice since best.',
#     'Agree thing country most.',
#     'Evening chair represent election though speak home.']

fake.sentence(nb_words=6, variable_nb_words=True, ext_word_list=None)
# 'To science be road without data view.'

fake.word(ext_word_list=None)
# 'if'

fake.paragraphs(nb=3, ext_word_list=None)
# [   'Show morning account blue but hit. Property nature dog green war family '
#     'win. Take talk difficult run big just himself.',
#     'Option idea according staff ten popular or. Position pretty stuff side '
#     'concern. Republican people their leg wear garden be question.',
#     'Generation from affect chance hard. Citizen front along so go traditional '
#     'foot. Western culture wonder tell security third off. Enough fine around '
#     'ten rule.']

fake.locale()
# 'hak_TW'

fake.sha1(raw_output=False)
# '8feb60f20bd9b6ce071efabd5bbd6a2f316fe62b'

fake.sha256(raw_output=False)
# 'a679be9b8bf89c7a58570c36306f570fc5138695ed32e8ca5d088a88cb7de077'

fake.uuid4()
# 'aaaf3a91-24f0-1e3b-15b5-d4cd66365c0e'

fake.language_code()
# 'ik'

fake.null_boolean()
# True

fake.password(length=10, special_chars=True, digits=True, upper_case=True, lower_case=True)
# '!8WcIPAOoo'

fake.md5(raw_output=False)
# '94a0d7c39257b02ac714aa3eead9f40d'

fake.boolean(chance_of_getting_true=50)
# False

fake.binary(length=1048576)
# (b'd\x12\xc6\xfb\xfe \xdf\x86\x86\xe0\x0ffC\x89\xf0\xb5\xff\x91\xb4\xe3'
#  b'p7\x0b\xb8\x17\xb9\x10\x84\xa5\xeet)i\x06\xdc/7\x97\x7f\xc0X\xdc+E'
#  b'\xfc\r\x18\x10\xe0\xdah\xcc*\x86EE\xfc\xc1\xa69I\x0c\x07\xee\x97\xca\xf7\x04'
#  b"uoS^\t\xbd2\xfd'\x1bS\xa3\x11m'6\xdc\x83a\xef\xc0\x84\xb5\xf6\xa7\xf5\x11["
#  b')2&p/\x9f"\x83\x13\xe0\x18\xe3\xab\xec\xc2\xf7\x8c\x19\xa6\xac&\xd5#;'
#  b'\xe4l\x84\x9f\x805\x1e\x89\x883\xce:\xad\xdf\x06\xe5:*s\xa6\x18\xd8"\x17'
#  b'\x83.a\x93J\xf7\xf7w\x88\x03W\x81\xb9\xe8\x08v\x9a!>\xcb;\x8b\xfcu'
#  b'\xa5\xa4N\xc7\xb4\xe1\x13<\xc9\xbf\xaa\xc5\xf31af\xfd\xb1\x03\xe8\xe2J5\xc1'
#  b'\xa5\xdc\xd4+k\xbf\xf2\x0e\xa2\xcb\\{\xab\r\xa3\xa8,\x96\xe2\x0eE\x86YW'
#  b' [\x9cy\xc1\xfa\xaf\x13\x1f\x1a\x18\x88pW\xd3\xc4\xf8x\x92\xefb\xa6\x9au'
#  b'[\x8b\xd4\xc6\xc1\xab\x07~\x91P\x18\x89\x95?\xbdO}#\x11\xa349\x1dSO/\xeb\xe1'
#  b':\x8f\\V\x85D]\xdb\x00\xfb\x9b\xee\xc0\xe1\x1e^\x0fo\xe5\xf0r\x146\x99'
#  b'\xde\x81\xcd\xcb\xf3\x02\x13Ok\x1b\xda\xbc\x7fG\xbf\xfaLA\xf0\x92\xf64?\xa0'
#  b'T\x9f\xad\xe2\xaa\xa8\x9c\x8fX\x17\xaa\x0e\xf6\x85\x82\xe2}Tv(\x94\x1f\x17C'
#  b'\xf7\xeb\x983\xe8\xc2\xee\x92l\xa3.\xeb`\xd4K\xd07X\x8f\xf1\xe2\xb7YO\x18cXO'
#  b'\x05\\\x01\xf0\x81\x13C\xcd\xa7\xbb\xbb\x8ac0\xfc\x9e`\x1d\x83\xe4'
#  b'\x16u\x13\xc8\xf3\xb9\x90\x13\xe6\xd1ZF\xe9:\x89B\x9a\xbf\xcd\xb0'
#  b'\x1a\xc2\xae\x9c\x9a\x81&Y\xb4\xc7\x88\x7f\xac=\xf3\xd5)\xc0T\xfc'
#  b'2\x08\xd5\xbcs\xc7>C\xc5\xccQZM\xfe\xdb>\xd6\xa4\xb4\x99H_E\xe1\xba\xb5y0'
#  b'%\xea\xd8&\xabO*\xf2yd\xdb\xd5][\xf5\t7\x82_\x08I\xf8I\xa9g\x1aF$'
#  b"@\x99\x06\x16\xfe\xe0\xcd?' v\xe6\x02\x077A\xe1(\x89\xd7\xe7?.\xdc]\x99\xb9E"
#  b'\x01\x83\x80\xdc\xb75\xffc\x91\xad\xd3\xe5\xa1\xf7\xc3\xf9l\x9d\xecC'
#  b"\x83\xcd\xa2t\x94\x05\\\x13\x8db\xc0\xe8\xdb\xbeg\xef6=88'\x95\xbd\xe4"
#  b'BG<\xfe\n`\x97)\x97\x98S\\\x08q\xd4[pE\xc2rs\xd7~\\M\xe8\x99/\xce\xefgC'
#  b'k\xa7\x94=x\xb5\x9f\xae_\x08\xe5f`\xac\xe6>Q\xd6\x1aM\x15\xc5\xba7'
#  b'\t\xbc\xa9\x83\xf2\xb0\x12\xd3\xd1\'\xb9\xc1\x81\xf8"\x8b\x8bP\x0c\xa4'
#  b'ur\xf3RRj\xc1\x0855X\x8e\x14\xbc\x17+\xd8\x13\xcee\x1c\xbd\x01\tq\xda"\xf1'
#  b'G\x0e\x85\x97A\xd3\x9f\xbar\xb4\xc4(\x8638AV\x88\xa0q\x9e:\x14\x8c'
#  b'\xf6\xcfG\xb8\xa1q\xaf=\t\x9d\x19\xe6\x919>\x9a\xddT\x03\xe9r]~\x19'
#  b"\xb5\xbc\xed\xbe\xfcG\tm\x04\x0f\xadH(\x06\xf9\xbcq,\xa7r'\x03l\x8a"
#  b'\xa3f(\xbb\xde(\xac\x9d\xe3\xd1\xff\x86\xef\r\xd0\x8a\xee\xdfnP'
#  b'\x87\xb1\xf1\x0e\xadL\x98\xa2m\xdf\xbf9\x9a\x8e\xcdD\xb5JWh\x80 n\xf4'
#  b'\x80[\x9c\xfb\xc3x\xd4\x19\x17\xf1\xe4\xf2\x9a\x12\xaah6\xdb\xa0i'
#  b'\xbf\xc8\xe3\rx\x85\xa7:\xb4>\xa6\xe10\x8dB\xf8O\xd3\x02\xdfgn\xc9\x9b'
#  b'\x15\x96\xb3\xd4M\xdc\xf4\xb3\x7f\x96 \xf3&\x92N\xbf\x04K\xe3\x82'
#  b'e\x7f\x8a\x80\xbfE\x02\xc3\x93nI0E\x81\x90\x1d\x165i\x1c\xd1\xd0O3'
#  b'|\xfe\xaa\xad1\xdb\x02\x9d\x0b\x10\x8f\x13\xeb\xd6\xc8\xca\x8d\xfa\xdfA'
#  b'\x9e\xf2\xbd\xee\xc7D]\x0c\xc1\x08\xab\xdcO?\xae9E?\xdd7\x04\xcd\x1e\xcc'
#  b'\xc0O$m\x98\xf6\x05R\xd9\x85\xd2\x07\xb9\xa6\xbaZ\xe3\xd0\xbf\xdf'
#  b'\xea\xef\x14}\x1d\xa72\xab\xfcQ\xa5")\xf9\xcd{\x87\xde\xda+\r\x1a\xf5G'
#  b'9\xfd\x00\xff\x1er\x00\xe6x\xbf\xb2\x8f\xcb\xfdwu\xb0\xbd\xfa\xc4|\x15\x9a('
#  b'N\xef\xff\xbb\xb8z\x07(\x92\x86\n\x9f\x8e\xcdg\x83N\xc1]9h\x8a\xc7A'
#  b'=\x1e\x9dN\x03\x0b\x03K"\xfd5$\x1a\xcb\xc3\xc6\xd2E@2\xf6V74')

fake.last_name()
# 'Powell'

fake.prefix_female()
# 'Mrs.'

fake.prefix_male()
# 'Mr.'

fake.first_name_male()
# 'Brandon'

fake.prefix()
# 'Dr.'

fake.first_name_female()
# 'Sara'

fake.name()
# 'Tammy Sanchez'

fake.suffix()
# 'DVM'

fake.name_female()
# 'Sharon Bridges'

fake.suffix_male()
# 'MD'

fake.last_name_male()
# 'Carpenter'

fake.first_name()
# 'Jeremiah'

fake.suffix_female()
# 'MD'

fake.name_male()
# 'Richard Jennings'

fake.last_name_female()
# 'Davila'

fake.phone_number()
# '(023)041-4266x9842'

fake.msisdn()
# '8851449003143'

fake.simple_profile(sex=None)
# {   'address': '98797 Sarah Highway\nSouth Kerryshire, TX 62809',
#     'birthdate': datetime.date(1916, 9, 10),
#     'mail': 'xshelton@hotmail.com',
#     'name': 'Samuel Diaz',
#     'sex': 'M',
#     'username': 'ysmith'}

fake.profile(fields=None, sex=None)
# {   'address': '846 Hill Crossroad Suite 682\nJeffreyton, VI 78611-8262',
#     'birthdate': datetime.date(1958, 5, 15),
#     'blood_group': 'AB+',
#     'company': 'Jacobs-Schneider',
#     'current_location': (Decimal('9.419852'), Decimal('-82.268422')),
#     'job': 'Community education officer',
#     'mail': 'devonjones@hotmail.com',
#     'name': 'Charles Nelson',
#     'residence': '87448 Evelyn Trail\nJoshuahaven, GU 54793',
#     'sex': 'M',
#     'ssn': '096-10-4725',
#     'username': 'janice46',
#     'website': [   'https://www.stewart-lee.org/',
#                    'https://montgomery.com/',
#                    'http://www.rodriguez.net/',
#                    'https://kramer.com/']}

fake.pylist(nb_elements=10, variable_nb_elements=True, *value_types)
# [   3859,
#     6000,
#     'fYTMRadbCHAbwRmPAEQi',
#     'https://www.nelson.com/privacy.php',
#     9418,
#     'XTVOGJKSDMmCZpVsAGzP',
#     'mFnEzEtLJpzjezkMUpBo',
#     datetime.datetime(2014, 8, 14, 12, 46, 39),
#     7807,
#     5744454990780.95,
#     'xWKyaXBHPMVrpvciSnjN']

fake.pyint()
# 5690

fake.pyfloat(left_digits=None, right_digits=None, positive=False)
# 257.83763

fake.pystruct(count=10, *value_types)
# (   [   'loLbsAZbWOzRxvvqwMCn',
#         2331,
#         1568,
#         'RyyEobFrHDkJdIEvOyNY',
#         'RyagUgszlHjxAHedsEai',
#         2385,
#         datetime.datetime(1976, 9, 3, 6, 17, 50),
#         -44200169552961.0,
#         'TwBmAOjUPQCbQJNDRJVy',
#         'ekzzyzLlZtEbVBUvOVqR'],
#     {   'always': 3143,
#         'and': datetime.datetime(1997, 12, 3, 0, 15, 25),
#         'hot': 'BzFMaxiDxbTrgGDmwtlM',
#         'line': 736,
#         'mother': Decimal('-1121180784.5'),
#         'once': 'GCiJYkHsHnrlWMiIrNpb',
#         'perhaps': 'LGPfbHvnUcHVTcOtYqfE',
#         'small': 'YGAUeApXFROXDUicHDiT',
#         'top': 'TNuehcPDVzrvLVbLwWUv'},
#     {   'defense': {   6: 'SyvkybWoUiOYnKevYFIO',
#                        7: [   'http://www.bryant.com/',
#                               'reYAcFVHYyCTnvDSfSgf',
#                               2468],
#                        8: {   6: 'iXPdBeWOhKaoXAuGtSBz',
#                               7: Decimal('-4461905400.763'),
#                               8: [   'xpHzJCPugIBgbtsYyjwr',
#                                      'deborahwhitney@stevens.com']}},
#         'finish': {   3: 'lCYvBqMKiVZoaQsGguNc',
#                       4: [   'cimIEFppRuQcwCTgmbRg',
#                              Decimal('-166892905363488.0'),
#                              'tina23@yahoo.com'],
#                       5: {   3: -137402049374.0,
#                              4: 'https://bridges-alexander.info/',
#                              5: [   'QDhEOgUYkKnKWSCyUUmK',
#                                     'ckvDNBuhwQCzgkvvacbd']}},
#         'human': {   8: 'dvPXpdwOHRtwAoqaBuzC',
#                      9: [   3726,
#                             'crystal95@ritter-cortez.com',
#                             Decimal('5273881802.5')],
#                      10: {   8: 6205,
#                              9: 3303,
#                              10: [   'https://wright.biz/main/categories/tag/author/',
#                                      'WZhkEcQEYzzYRhvRwVyK']}},
#         'knowledge': {   7: Decimal('7033939413.7'),
#                          8: [   Decimal('27194.9827203247'),
#                                 'xrEQOjOqMrNOFWkJIaKI',
#                                 -76.0],
#                          9: {   7: 548156804461.3,
#                                 8: 'HvIQKaPNmGXlAJOLBVrP',
#                                 9: [   'steEsLjqcNyEpzKPXolo',
#                                        'https://simmons.info/index.htm']}},
#         'night': {   5: 'xhynZPHzvMuvsPJjWGap',
#                      6: [   'marypalmer@stewart.info',
#                             Decimal('23415630.16'),
#                             1693],
#                      7: {   5: 'FHijdrlGpyeqKnCRoPZO',
#                             6: 9161,
#                             7: [   'smithmatthew@riley.biz',
#                                    'brennanrobert@hotmail.com']}},
#         'particularly': {   1: Decimal('67932261483114.3'),
#                             2: [   'GkmgQPeIGhZUKeRobERU',
#                                    3713,
#                                    'http://perkins.org/'],
#                             3: {   1: 'NnPmiANiWynVLFtzxkrg',
#                                    2: 'BdDSkAoxACXfkEMRjtFM',
#                                    3: ['mscDDHCfgLgCheFEaugi', 5291]}},
#         'perhaps': {   2: 3070,
#                        3: [1449, 1131, 'woodsmelissa@hotmail.com'],
#                        4: {   2: 'http://www.raymond.net/',
#                               3: 'NTTWsvbakVxbBpoYAKEv',
#                               4: [   Decimal('7962706419754.4'),
#                                      'http://price-flores.com/faq/']}},
#         'red': {   4: Decimal('-8471.27592616'),
#                    5: [-7741.4122, 5206, Decimal('-909.60336')],
#                    6: {   4: 'uNuiTUpyuJaLaMsyJUwj',
#                           5: 'qfisher@morris-duke.net',
#                           6: ['vwSpcPprFLBzjLjKQzws', 'DJWHPJyjrZsiMdcqfhLn']}},
#         'whatever': {   9: 'AWPPTMcaJVSZFfrjYopb',
#                         10: [   'rUOJQZuiWsLouQyIxMDF',
#                                 406,
#                                 'oHliMEBXCoeCnzUNmxcU'],
#                         11: {   9: 'http://short-conner.com/',
#                                 10: 'brownjennifer@gmail.com',
#                                 11: [   'TAyGxkAKjuFgfOmVtsMS',
#                                         'smiller@zuniga-kim.com']}}})

fake.pystr(min_chars=None, max_chars=20)
# 'cnTnbCBBsVRvfpmSjeiB'

fake.pyset(nb_elements=10, variable_nb_elements=True, *value_types)
# {Decimal('48020637354.31'), 'akpWdOhnYTKUrtmKKOfa', 'WiEAQHVXGIClhhVilAvN', Decimal('-82732.345'), 55, datetime.datetime(1978, 8, 11, 6, 55, 33), 'gsIBYSIkfAqLjJZUmbcI'}

fake.pydecimal(left_digits=None, right_digits=None, positive=False)
# Decimal('5253488444169.74')

fake.pybool()
# False

fake.pydict(nb_elements=10, variable_nb_elements=True, *value_types)
# {   'help': 'nsmith@gmail.com',
#     'imagine': 'YmQOTDRakokVbaaRRpEU',
#     'middle': 'DzxLjHhTlnqGGetbSroq',
#     'notice': 'HFqkAVzivVaMQAzBquPV',
#     'own': 'https://www.walker-fischer.info/wp-content/home.html',
#     'phone': Decimal('-173.54937122312'),
#     'put': 'BPadskCgVMXoYlMcdQUL',
#     'section': 'aforbes@martinez.com',
#     'site': 'john66@gmail.com',
#     'themselves': datetime.datetime(1982, 4, 5, 3, 6, 45),
#     'worker': 4249}

fake.pytuple(nb_elements=10, variable_nb_elements=True, *value_types)
# (   datetime.datetime(1982, 6, 17, 11, 26, 59),
#     datetime.datetime(1982, 2, 11, 15, 25, 43),
#     'uYDiWHQJzDpJlRgJjYLg',
#     1671,
#     'foxsean@yahoo.com',
#     'mqtedleoTJTFPevgFVcC',
#     'howardkendra@flores.com',
#     'bperry@hotmail.com',
#     'xsolis@gmail.com',
#     'perezsamantha@evans-gonzalez.com',
#     'JiwFQnFOPBKVJAdBILDM',
#     Decimal('-1744679.0'),
#     9661)

fake.pyiterable(nb_elements=10, variable_nb_elements=True, *value_types)
# [   Decimal('609583064736.15'),
#     'hdZuthNdotSFwPrOYcXe',
#     'http://www.gallegos-ruiz.org/login.html',
#     2614,
#     'http://arias-stone.com/blog/category/main/register/',
#     39119.6275122,
#     'robertmurphy@collins-hamilton.com',
#     'iNMAfWoKxnFCwQNICfIt',
#     2327]

fake.itin()
# '950-92-5739'

fake.ssn(taxpayer_identification_number_type="SSN")
# '448-30-9247'

fake.ein()
# '53-1062629'

fake.user_agent()
# 'Mozilla/5.0 (compatible; MSIE 9.0; Windows 98; Win 9x 4.90; Trident/4.1)'

fake.safari()
# ('Mozilla/5.0 (Macintosh; U; Intel Mac OS X 10_9_0 rv:5.0; mag-IN) '
#  'AppleWebKit/533.11.5 (KHTML, like Gecko) Version/4.0.1 Safari/533.11.5')

fake.linux_platform_token()
# 'X11; Linux i686'

fake.linux_processor()
# 'x86_64'

fake.chrome(version_from=13, version_to=63, build_from=800, build_to=899)
# ('Mozilla/5.0 (Windows NT 5.01) AppleWebKit/5310 (KHTML, like Gecko) '
#  'Chrome/35.0.864.0 Safari/5310')

fake.windows_platform_token()
# 'Windows 95'

fake.mac_platform_token()
# 'Macintosh; U; PPC Mac OS X 10_7_5'

fake.mac_processor()
# 'U; Intel'

fake.internet_explorer()
# 'Mozilla/5.0 (compatible; MSIE 9.0; Windows NT 5.01; Trident/5.0)'

fake.firefox()
# ('Mozilla/5.0 (Windows NT 5.2; it-IT; rv:1.9.2.20) Gecko/2015-10-04 09:40:19 '
#  'Firefox/5.0')

fake.opera()
# 'Opera/9.22.(X11; Linux i686; gv-GB) Presto/2.9.164 Version/10.00'


```

